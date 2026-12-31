package trust

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
	gotrust "github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/go-files/filestest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestTheTempFoldersRefusalsAreInTheWordsOfTheTempFolder: go-files's refusal of
// the walk, of a folder trusttest lets its group write, is an *Unsafe with the
// walk's words and its fix, a temp folder inside the work tree is an *Unsafe
// that says so with the fix of moving it, whether the last check or the walk's
// Who.Apart refused it, and any other error is the one given. Planted: the
// walk's refusal passed on as it is; the work tree's refusal dropped; the
// walk's Who.Apart refusal taken as any other refusal of the walk, with no fix.
func TestTheTempFoldersRefusalsAreInTheWordsOfTheTempFolder(t *testing.T) {
	t.Parallel()
	loose := filepath.Join(filestest.Private(t), "cache")
	if err := os.Mkdir(loose, 0o700); err != nil {
		t.Fatal(err)
	}
	trusttest.Loosen(t, loose, trusttest.GroupWrites)
	_, err := walk(loose, Folder, gotrust.Who{})
	walked, ok := errors.AsType[*gotrust.Unsafe](err)
	if !ok || walked.Fix == (gotrust.Fix{}) {
		t.Fatalf("the walk of a folder its group may write = %v: want go-files's *Unsafe with a fix", err)
	}
	var u *Unsafe
	tree := []Apart{WorkTree("/w")}
	never := func(Apart) bool { return false }
	if err := refusal(fmt.Errorf("temp: %w", walked), tree, never); !errors.As(err, &u) || u.Observed != walked.Observed || len(u.Fix) == 0 {
		t.Errorf("the walk's refusal = %v: want an *Unsafe in its words with a fix", err)
	}
	if err := refusal(fmt.Errorf("/w/tmp: %w", gotrust.ErrInside), tree, never); !errors.As(err, &u) || !strings.Contains(u.Observed, "work tree") || !strings.Contains(strings.Join(u.Fix, "\n"), "outside the work tree") {
		t.Errorf("ErrInside = %v: want an *Unsafe that names the work tree", err)
	}
	apart := gotrust.Unsafe{Path: "/w", Observed: "/w is a folder it is kept apart from"}
	if err := refusal(fmt.Errorf("temp: %w", errors.Join(&apart, gotrust.ErrInside)), tree, never); !errors.As(err, &u) || !strings.Contains(u.Observed, "work tree") || !strings.Contains(strings.Join(u.Fix, "\n"), "outside the work tree") {
		t.Errorf("the walk's refusal by Who.Apart = %v: want an *Unsafe that names the work tree, with the fix of moving it", err)
	}
	other := errors.New("disk full")
	two := []Apart{WorkTree("/w"), {Name: "the source folder", Dir: "/s"}}
	if err := refusal(gotrust.ErrInside, two, never); !errors.As(err, &u) || !strings.Contains(u.Observed, "holds, the work tree '/w' or the source folder '/s': ") {
		t.Errorf("ErrInside of a folder that is not told = %v: want an *Unsafe that names both", err)
	}
	if err := refusal(other, tree, never); !errors.Is(err, other) || errors.As(err, &u) {
		t.Errorf("another error = %v: want it as it is", err)
	}
}

// TestTheFoldersKeptApartAreAbsoluteAndThere: an empty entry is
// left out, a folder that is there is kept as an absolute clean path, and one
// that is not there is an *Unsafe before anything is made. Planted: the missing
// folder passed on to go-files.
func TestTheFoldersKeptApartAreAbsoluteAndThere(t *testing.T) {
	t.Parallel()
	here := t.TempDir()
	got, err := theirs([]Apart{{}, WorkTree(here + "/."), WorkTree(here), WorkTree("")})
	if err != nil || len(got) != 1 || got[0] != WorkTree(filepath.Clean(here)) {
		t.Errorf("theirs(here) = %v, %v: want [%s]", got, err, here)
	}
	var u *Unsafe
	if _, err := theirs([]Apart{WorkTree(filepath.Join(here, "gone"))}); !errors.As(err, &u) || !strings.Contains(u.Observed, "cannot be checked") {
		t.Errorf("theirs(missing) = %v: want an *Unsafe", err)
	}
}

// TestTheStableTempFolderIsTmpInTheTempFolderOfTheAccount:
// StableTemp answers a folder named tmp, at 0700, in go-files's folder for
// gragas, the same one on a second call, and one inside the work tree is
// refused. Planted: a path that moves between calls.
func TestTheStableTempFolderIsTmpInTheTempFolderOfTheAccount(t *testing.T) {
	t.Parallel()
	// The run's temp folder, which TestMain's testenv.Main points every temp
	// variable at; no other test of the package asks for go-files' folder.
	base := os.TempDir()
	first, err := StableTemp(nil)
	if err != nil {
		t.Fatalf("StableTemp(nil) in %s: %v", base, err)
	}
	if filepath.Base(first) != "tmp" || !strings.Contains(filepath.Base(filepath.Dir(first)), "gragas") {
		t.Errorf("StableTemp = %s: want a folder tmp in one named gragas… in the temp folder", first)
	}
	if second, err := StableTemp(nil); err != nil || second != first {
		t.Errorf("second call %q, %v, first %q: the folder moved", second, err, first)
	}
	var u *Unsafe
	if _, err := StableTemp([]Apart{WorkTree(filepath.Dir(filepath.Dir(first)))}); !errors.As(err, &u) {
		t.Errorf("StableTemp inside the work tree = %v: want an *Unsafe", err)
	}
}

// ownHomes makes a temporary folder of the test's own, so no other test's sweep
// is in its Homes, and answers the variable and the value that the test sets
// itself, as t.Setenv(ownHomes(t)): paralleltest reads there that the test is
// not parallel. Where the system reads more than one, the others are set here.
// A Home that another sweep is still removing is there and has a new time, so a
// sweep leaves it to that one, and a look finds it.
func ownHomes(t *testing.T) (name, dir string) {
	t.Helper()
	dir = filestest.Private(t)
	names := configtest.TempNames(t)
	for _, other := range names[1:] {
		t.Setenv(other, dir)
	}
	return names[0], dir
}

// TestSweepHomesRemovesTheHomesNoRunHolds: a Home whose run has
// ended is removed with its hold file, and one a run still holds stays, and so
// does what RunHome could not have made.
//
// Risk: a sweep that removes a Home a live step is writing in, or one that
// leaves for good a Home a step could not remove.
func TestSweepHomesRemovesTheHomesNoRunHolds(t *testing.T) {
	t.Setenv(ownHomes(t))
	held, removeHeld, err := RunHome(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	left, removeLeft, err := RunHome(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = removeHeld() })
	t.Cleanup(func() { _ = removeLeft() }) // the sweep takes the Home, and this closes the folder it was made in
	// A run whose Home holds a folder its program left read-only and that
	// no step removed: the sweep removes it whole.
	stuck := filepath.Join(left, "stuck")
	if err := os.Mkdir(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stuck, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stuck, 0o555); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(1, 0) // long past, so older than any sweep age
	if err := os.Chtimes(left, old, old); err != nil {
		t.Fatal(err)
	}
	if err := SweepHomes(nil, nil, time.Hour); err != nil {
		t.Fatalf("SweepHomes = %v", err)
	}
	if _, err := os.Stat(left); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the left Home %s is there after a sweep: Stat = %v", left, err)
	}
	if _, err := os.Stat(held); err != nil {
		t.Errorf("the held Home %s was swept: Stat = %v", held, err)
	}
}

// TestAFreshFolderIsNeverSwept: SweepHomes takes an old Home and
// leaves an older FreshFolder beside it, and a prefix that starts as a Home's is
// refused, so no FreshFolder is ever one SweepHomes can take.
//
// Risk: a sweep by any gragas step on the machine that removes a pre-push
// worktree mid-run, because its folder looks like a Home that no run holds.
func TestAFreshFolderIsNeverSwept(t *testing.T) {
	t.Setenv(ownHomes(t))
	for _, prefix := range []string{"run-", "run-gragas-"} {
		if dir, _, err := FreshFolder(nil, nil, prefix); err == nil {
			t.Errorf("FreshFolder(%q) = %s, want a refusal: a sweep would read it as a Home", prefix, dir)
		}
	}
	home, removeHome, err := RunHome(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = removeHome() })
	kept, removeKept, err := FreshFolder(nil, nil, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := removeKept(); err != nil {
			t.Errorf("the removal of the fresh folder = %v", err)
		}
	})
	if got := filepath.Base(kept); !strings.HasPrefix(got, testPrefix) {
		t.Errorf("FreshFolder = %s, want %s*", kept, testPrefix)
	}
	// Never swept by place: the folder SweepHomes reads, the Homes' folder,
	// neither holds a FreshFolder nor lies inside the folder that does.
	homes, work := filepath.Dir(home), filepath.Dir(kept)
	if within(homes, kept) || within(work, homes) {
		t.Errorf("FreshFolder = %s, want it in a folder of its own, not under the Homes' folder %s or holding it", kept, homes)
	}
	// The trust walk, not a mode read: no name on the way to the
	// folder, the folder included, can be written by another account.
	if _, err := Walk(temp(), kept, Who{NoLinks: true}); err != nil {
		t.Fatalf("the fresh folder %s is not one only this account can write: %v", kept, err)
	}
	old := time.Unix(1, 0) // long past, so older than any sweep age
	for _, dir := range []string{home, kept} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := SweepHomes(nil, nil, time.Hour); err != nil {
		t.Fatalf("SweepHomes = %v", err)
	}
	if _, err := os.Stat(home); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the old Home %s is there after a sweep: Stat = %v", home, err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("the fresh folder %s was swept: Stat = %v", kept, err)
	}
}

// within reports whether path is dir or lies inside it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// TestAFreshFolderIsItsCallersAloneAndGoesWithItsRemoval: two
// calls make two folders; the removal one answers takes its folder and all it
// holds and leaves the other; a temp folder inside a folder of apart is an
// *Unsafe and nothing is made; and a prefix that would name a folder outside
// the account's temp folder is refused before anything is made.
//
// Risk: one use's removal that takes a scan's folder beside it, a
// scratch folder made inside the tree it checks, where a head can commit a
// file the tools read, or a prefix that leaves the temp folder.
func TestAFreshFolderIsItsCallersAloneAndGoesWithItsRemoval(t *testing.T) {
	t.Parallel()
	one, removeOne, err := FreshFolder(nil, nil, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	other, removeOther, err := FreshFolder(nil, nil, testPrefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = removeOther() })
	if one == other {
		t.Fatalf("two calls answered the one folder %s", one)
	}
	if err := os.WriteFile(filepath.Join(one, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(one, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := removeOne(); err != nil {
		t.Fatalf("the removal of %s = %v", one, err)
	}
	if _, err := os.Stat(one); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the removed folder %s is there: Stat = %v", one, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("the removal of %s took %s beside it: Stat = %v", one, other, err)
	}
	var u *Unsafe
	if dir, _, err := FreshFolder([]Apart{WorkTree(filepath.Dir(filepath.Dir(other)))}, nil, testPrefix); !errors.As(err, &u) {
		t.Errorf("FreshFolder kept apart from the folder holding the temp folder = %s, %v: want an *Unsafe", dir, err)
	}
	for _, prefix := range []string{"../store-", "a/b-"} {
		if dir, _, err := FreshFolder(nil, nil, prefix); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("FreshFolder(%q) = %s, %v: want a refusal matching fs.ErrInvalid", prefix, dir, err)
		}
	}
}

// TestARunHomeThroughALinkedTempFolderIsGivenByItsRealPath: with the temporary
// folder reached through a link, as macOS's own is, RunHome answers the Home
// by the path with no link in it, and its removal takes that folder. A
// sandboxed step's block is granted the Home by the path RunHome answers, and
// go-proc takes a read-write folder by its real path alone. go-files answers
// the folder so (appdirs.Temp): this holds it where a step depends on it.
// Risk: every sandboxed step not run where the temporary folder is a link.
func TestARunHomeThroughALinkedTempFolderIsGivenByItsRealPath(t *testing.T) {
	real, link := filestest.Private(t), filepath.Join(filestest.Private(t), "link")
	testenv.Link(t, real, link)
	names := configtest.TempNames(t)
	t.Setenv(names[0], link)
	for _, name := range names[1:] {
		t.Setenv(name, link)
	}
	home, remove, err := RunHome(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := filepath.EvalSymlinks(home); err != nil || resolved != home || !within(real, home) {
		t.Errorf("the Home = %s, by its real path %s, %v; want it answered so, below %s", home, resolved, err, real)
	}
	if err := remove(); err != nil {
		t.Errorf("the removal = %v", err)
	}
	if _, err := os.Lstat(home); err == nil {
		t.Errorf("the Home %s is left after its removal", home)
	}
}

// TestARunHomeWithAReadOnlyFolderIsRemovedWhole: the Home's own
// removal, at the end of a step, empties a folder its program left read-only
// (0555) with a file in it, as the go command leaves a module cache, and
// removes the Home itself.
//
// Risk: a Home left behind for good by a step that ran a tool that wrote
// read-only folders, one a sweep would have to find.
func TestARunHomeWithAReadOnlyFolderIsRemovedWhole(t *testing.T) {
	t.Parallel()
	home, remove, err := RunHome(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(home, "mod", "deep"), 0o755) })
	deep := filepath.Join(home, "mod", "deep")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{deep, filepath.Join(home, "mod")} {
		if err := os.Chmod(d, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	if err := remove(); err != nil {
		t.Fatalf("the removal of a Home with read-only folders in it = %v", err)
	}
	if _, err := os.Stat(home); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the Home %s is there after its removal: Stat = %v", home, err)
	}
}

// TestARunHomeRemovalLeavesWhatALinkInItPointsAt: a program
// links a read-only folder outside its Home into the Home. The removal takes
// the link and nothing it points at: the folder keeps its file and its mode.
//
// Risk: the write bit given to a Home's own folders reaches a folder outside
// the Home through a link, or its content is removed.
func TestARunHomeRemovalLeavesWhatALinkInItPointsAt(t *testing.T) {
	t.Parallel()
	home, remove, err := RunHome(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(outside, "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(outside, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(outside, 0o755) })
	before, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, outside, filepath.Join(home, "link"))
	if err := remove(); err != nil {
		t.Fatalf("the removal = %v", err)
	}
	if _, err := os.Stat(home); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the Home %s is there after its removal: Stat = %v", home, err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("what the link points at lost its file: Stat = %v", err)
	}
	if after, err := os.Stat(outside); err != nil || after.Mode() != before.Mode() {
		t.Errorf("what the link points at = %v, %v, want the mode it had, %v", after, err, before.Mode())
	}
}

// TestTwoSweepsAtOnceOverTheSameOldHomesBothEndWithoutAnError: two gragas runs
// on one machine sweep at once, and each lists the same old Homes, so the
// slower meets a Home the other has taken. Each sweep ends without an error,
// and no old Home is there after them. Risk: a step fails, and the push
// with it, for a sweep that did its work.
func TestTwoSweepsAtOnceOverTheSameOldHomesBothEndWithoutAnError(t *testing.T) {
	t.Setenv(ownHomes(t))
	const homes, sweepers = 12, 4
	made := make([]string, 0, homes)
	old := time.Unix(1, 0)
	for range homes {
		home, remove, err := RunHome(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = remove() })
		for _, sub := range []string{"a/b/c", "d/e"} {
			if err := os.MkdirAll(filepath.Join(home, sub), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, sub, "x"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(home, old, old); err != nil {
			t.Fatal(err)
		}
		made = append(made, home)
	}
	errs := make(chan error, sweepers)
	start := make(chan struct{})
	for range sweepers {
		go func() {
			<-start
			err := SweepHomes(nil, nil, time.Hour)
			errs <- err
		}()
	}
	close(start)
	for range sweepers {
		if err := <-errs; err != nil {
			t.Errorf("a sweep at the same time as others = %v, want none", err)
		}
	}
	for _, home := range made {
		if _, err := os.Stat(home); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the old Home %s is there after the sweeps: Stat = %v", home, err)
		}
	}
}

// TestASweepRemovesAgainAHomeItsRemovalLeft: a removal that meets another
// sweep in the same Home may answer no error with the Home still there, its
// modification time new, so no sweep would take it again before it is old once
// more. The sweep removes it again until it is gone. Risk: an old Home stays.
func TestASweepRemovesAgainAHomeItsRemovalLeft(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "run-left", "a"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := configtest.Root(t, dir)
	calls := 0
	err := sweepHome(root, "run-left", func(r *os.Root, name string) error {
		if calls++; calls < 3 {
			return nil
		}
		return confine.RemoveAllOwned(r, name)
	}, lookAt)
	if err != nil {
		t.Errorf("sweepHome = %v, want none", err)
	}
	if _, err := root.Lstat("run-left"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the Home is there after %d removals: Lstat = %v", calls, err)
	}
}

// TestASweepSaysAHomeThatStays: a removal that answers nil every time and leaves
// the Home is an error that names it, after removeTries removals. Risk: a Home
// that can't be removed is taken for gone.
func TestASweepSaysAHomeThatStays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "run-left"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := configtest.Root(t, dir)
	calls := 0
	err := sweepHome(root, "run-left", func(*os.Root, string) error { calls++; return nil }, lookAt)
	at, ok := errors.AsType[*fs.PathError](err)
	if !ok || at.Path != filepath.Join(root.Name(), "run-left") || calls != removeTries {
		t.Errorf("sweepHome = %v after %d removals, want an *fs.PathError naming the Home after %d", err, calls, removeTries)
	}
}

// TestALookThatCannotTellSendsTheSweepRoundAgain: a look at the Home that fails
// otherwise than "not there" counts as still there, and so does a later removal
// that fails: the next look decides. A look that never can tell is in the error.
// Risk: a sweep that did its work is reported as one that failed.
func TestALookThatCannotTellSendsTheSweepRoundAgain(t *testing.T) {
	t.Parallel()
	root := configtest.Root(t, t.TempDir())
	removals, looks := 0, 0
	err := sweepHome(root, "run-left", func(*os.Root, string) error {
		if removals++; removals > 1 {
			return fs.ErrPermission
		}
		return nil
	}, func(*os.Root, string) error {
		if looks++; looks == 1 {
			return fs.ErrPermission
		}
		return fs.ErrNotExist
	})
	if err != nil || removals != 2 {
		t.Errorf("sweepHome = %v after %d removals, want none after 2", err, removals)
	}
	err = sweepHome(root, "run-left", func(*os.Root, string) error { return nil },
		func(*os.Root, string) error { return fs.ErrPermission })
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("sweepHome with no look that can tell = %v, want the look's error in it", err)
	}
}
