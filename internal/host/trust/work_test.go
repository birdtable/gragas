package trust

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The modes of the helper process, its first argument; the next is the folder
// it works in.
const (
	useAndBeKilled = "use-and-be-killed"
	sweepBeside    = "sweep-beside"
)

// tail is a random tail as confine.MkdirFresh writes one.
const tail = "0123456789abcdef"

// TestTheHelperRunsOnlyWhenRerun is a second gragas, run only as a child of
// configtest.Rerun: it makes a held folder, fills it and is killed by the
// system's kill, which nothing catches, or it sweeps beside its parent. In a
// run of the tests it does nothing.
func TestTheHelperRunsOnlyWhenRerun(t *testing.T) {
	t.Parallel() // in a rerun child this is the only test that runs
	args, ok := configtest.Helper()
	if !ok {
		return
	}
	if len(args) != 2 {
		t.Fatalf("the helper was given %q", args)
	}
	root := rootOf(t, args[1])
	switch args[0] {
	case useAndBeKilled:
		name, _, err := makeHeld(root, "store-", hold)
		if err != nil {
			t.Fatal(err)
		}
		fill(t, filepath.Join(args[1], name))
		self, err := os.FindProcess(os.Getpid())
		if err != nil {
			t.Fatal(err)
		}
		if err := self.Kill(); err != nil {
			t.Fatal(err)
		}
		<-t.Context().Done() // the kill ends the process here
	case sweepBeside:
		if err := sweepLeft(root); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("the helper was given %q", args)
	}
}

// rootOf is dir opened as a root until the test ends.
func rootOf(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

// fill puts a file in dir and one in a folder its program left read-only.
func fill(t *testing.T, dir string) {
	t.Helper()
	filestest.WriteFile(t, filepath.Join(dir, "rulebook.db"), []byte("x"))
	deep := filepath.Join(dir, "mod")
	if err := os.Mkdir(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(deep, "x"), []byte("x"))
	if err := os.Chmod(deep, 0o555); err != nil {
		t.Fatal(err)
	}
}

// namesIn is every name in the folder root is opened at, sorted.
func namesIn(t *testing.T, root *os.Root) []string {
	t.Helper()
	entries, err := entriesOf(root)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names
}

// TestAFolderWhoseOwnerWasKilledIsTakenAwayByTheNextRun: a second process makes
// a folder, fills it, a read-only folder in it, and is killed. The folder and
// its lock file are there after the kill, and the next sweep takes both.
//
// Risk: each killed run leaves a whole database file in the temp folder for
// good, so the disk fills.
func TestAFolderWhoseOwnerWasKilledIsTakenAwayByTheNextRun(t *testing.T) {
	t.Parallel()
	dir := filestest.Private(t)
	root := rootOf(t, dir)
	if code, out, err := configtest.Rerun(t.Context(), useAndBeKilled, dir); code == 0 {
		t.Fatalf("the owner was not killed: exit %d, %v\n%s", code, err, out)
	}
	left := namesIn(t, root)
	if len(left) != 2 || left[1] != left[0]+lockSuffix || !isFresh(left[0]) {
		t.Fatalf("the killed owner left %q: want its folder and its lock file", left)
	}
	if _, err := os.Stat(filepath.Join(dir, left[0], "mod", "x")); err != nil {
		t.Fatalf("the killed owner's folder was not filled: %v", err)
	}
	if err := sweepLeft(root); err != nil {
		t.Fatalf("sweepLeft = %v", err)
	}
	if got := namesIn(t, root); len(got) != 0 {
		t.Errorf("a sweep after the owner was killed left %q", got)
	}
}

// TestAFolderALiveRunHoldsIsNotTakenAway: a folder this process holds, made
// long ago by its time, is there with what it holds after a sweep by a second
// process and after one by this process; its removal then takes it and its lock
// file.
//
// Risk: a run's database file removed under it by another run of gragas.
func TestAFolderALiveRunHoldsIsNotTakenAway(t *testing.T) {
	t.Parallel()
	dir := filestest.Private(t)
	root := rootOf(t, dir)
	name, held, err := makeHeld(root, "store-", hold)
	if err != nil {
		t.Fatal(err)
	}
	fill(t, filepath.Join(dir, name))
	old := time.Unix(1, 0) // long past: age alone never says a folder is left
	for _, n := range []string{name, name + lockSuffix} {
		if err := os.Chtimes(filepath.Join(dir, n), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if code, out, err := configtest.Rerun(t.Context(), sweepBeside, dir); code != 0 || err != nil {
		t.Fatalf("the sweep of a second process: exit %d, %v\n%s", code, err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, name, "mod", "x")); err != nil {
		t.Errorf("a second process's sweep took the folder this one holds: %v", err)
	}
	if err := sweepLeft(root); err != nil {
		t.Fatalf("sweepLeft = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, name, "mod", "x")); err != nil {
		t.Errorf("a sweep of this process took a folder it holds: %v", err)
	}
	if err := drop(root, name, held); err != nil {
		t.Fatalf("drop = %v", err)
	}
	if got := namesIn(t, root); len(got) != 0 {
		t.Errorf("the owner's removal left %q", got)
	}
}

// TestFreshFolderTakesAwayWhatAKilledRunLeft: the call a caller makes
// is the one that sweeps, in the folder it makes its own in, and the folder it
// answers is held.
//
// Risk: a sweep that is right and that nothing runs.
func TestFreshFolderTakesAwayWhatAKilledRunLeft(t *testing.T) {
	t.Parallel()
	one, removeOne, err := FreshFolder(nil, "gragas-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := removeOne(); err != nil {
			t.Error(err)
		}
	})
	work := rootOf(t, filepath.Dir(one))
	if l, err := lock.TakeIn(work, filepath.Base(one)+lockSuffix, ""); !lock.IsHeld(err) {
		t.Errorf("the lock of the folder FreshFolder answered: %v, want it held", errors.Join(err, l.Release()))
	}
	made, left, err := confine.MkdirFresh(work, pendingPrefix+"gragas-test-")
	if err != nil {
		t.Fatal(err)
	}
	if err := made.Close(); err != nil {
		t.Fatal(err)
	}
	_, removeTwo, err := FreshFolder(nil, "gragas-test-")
	if err != nil {
		t.Fatal(err)
	}
	if err := removeTwo(); err != nil {
		t.Error(err)
	}
	if _, err := work.Lstat(left); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("FreshFolder left the folder %s of a killed run: Lstat = %v", left, err)
	}
	if _, err := os.Stat(one); err != nil {
		t.Errorf("FreshFolder took %s, which this process holds: %v", one, err)
	}
}

// TestASweepTakesOnlyWhatAKilledRunLeft: a folder killed before its lock was
// taken, and a lock file whose folder is gone, are taken. What gragas did not
// make stays, and so does a folder with no lock file, which an older gragas
// made and may still use, and a link at a name a sweep takes, with what it
// points at.
//
// Risk: a sweep that removes the folder of an older gragas mid-run, or one led
// out of the temp folder by a link.
func TestASweepTakesOnlyWhatAKilledRunLeft(t *testing.T) {
	t.Parallel()
	dir, outside := filestest.Private(t), t.TempDir()
	root := rootOf(t, dir)
	filestest.WriteFile(t, filepath.Join(outside, "keep"), []byte("x"))
	stay := []string{"copy-" + tail, "new-notes", "notes", "run-1.lock"}
	for _, n := range []string{"copy-" + tail, "new-notes", "notes", "new-store-" + tail} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"run-1.lock", "held-" + tail + lockSuffix} {
		filestest.WriteFile(t, filepath.Join(dir, n), nil)
	}
	if err := sweepLeft(root); err != nil {
		t.Fatalf("sweepLeft = %v", err)
	}
	if got := namesIn(t, root); !slices.Equal(got, stay) {
		t.Errorf("after a sweep the folder holds %q, want %q", got, stay)
	}
	link := "new-link-" + tail
	testenv.Link(t, outside, filepath.Join(dir, link))
	if err := sweepLeft(root); err != nil {
		t.Fatalf("sweepLeft = %v", err)
	}
	if _, err := root.Lstat(link); err != nil {
		t.Errorf("the sweep took a link: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Errorf("the sweep followed a link: %v", err)
	}
}

// TestASweepBetweenAMakeAndItsLockFailsNoCaller: a sweep that takes the folder
// after its make and before its lock costs that folder alone: another is made
// and held, and nothing of the first is left. Where every try is taken the
// error is answered, and no folder is left.
//
// Risk: a load refused, when nothing is wrong, because another gragas started
// at the same moment.
func TestASweepBetweenAMakeAndItsLockFailsNoCaller(t *testing.T) {
	t.Parallel()
	root := rootOf(t, filestest.Private(t))
	tries := 0
	name, held, err := makeHeld(root, "store-", func(root *os.Root, name string) (*lock.Lock, error) {
		if tries++; tries == 1 {
			if err := sweepLeft(root); err != nil {
				t.Errorf("sweepLeft = %v", err)
			}
		}
		return hold(root, name)
	})
	if err != nil || tries != 2 {
		t.Fatalf("makeHeld beside a sweep = %v after %d tries, want a folder at the second", err, tries)
	}
	if got, want := namesIn(t, root), []string{name, name + lockSuffix}; !slices.Equal(got, want) {
		t.Errorf("the folder holds %q, want %q", got, want)
	}
	if err := drop(root, name, held); err != nil {
		t.Fatal(err)
	}
	tries = 0
	if name, _, err := makeHeld(root, "store-", func(root *os.Root, name string) (*lock.Lock, error) {
		tries++
		return nil, errors.Join(lock.Held{}, confine.RemoveAllOwned(root, pendingPrefix+name))
	}); !lock.IsHeld(err) || tries != makeTries {
		t.Errorf("makeHeld with every folder taken = %s, %v after %d tries, want the lock's refusal after %d", name, err, tries, makeTries)
	}
	if got := namesIn(t, root); len(got) != 0 {
		t.Errorf("after the refusal the folder holds %q", got)
	}
}

// TestAFolderWhoseLockIsHeldElsewhereIsNotNamed: hold answers the lock's
// refusal, and the pending folder is gone, so no folder is ever under its name
// with its lock in another's hands.
func TestAFolderWhoseLockIsHeldElsewhereIsNotNamed(t *testing.T) {
	t.Parallel()
	root := rootOf(t, filestest.Private(t))
	name := "store-" + tail
	other, err := lock.TakeIn(root, name+lockSuffix, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := other.Release(); err != nil {
			t.Error(err)
		}
	})
	if err := root.Mkdir(pendingPrefix+name, 0o700); err != nil {
		t.Fatal(err)
	}
	if l, err := hold(root, name); !lock.IsHeld(err) {
		t.Errorf("hold = %v, want the lock's refusal", errors.Join(err, l.Release()))
	}
	if got, want := namesIn(t, root), []string{name + lockSuffix}; !slices.Equal(got, want) {
		t.Errorf("the folder holds %q, want %q", got, want)
	}
}

// TestAFolderThatCannotBeRemovedKeepsItsLockFileForALaterSweep: the removal
// says why and leaves the lock file, let go of; a sweep says so too and still
// takes the folder beside it; and once the folder can be removed a sweep
// takes it.
//
// Risk: a folder left with no lock file is one no sweep ever takes.
func TestAFolderThatCannotBeRemovedKeepsItsLockFileForALaterSweep(t *testing.T) {
	t.Parallel()
	dir := filestest.Private(t)
	root := rootOf(t, dir)
	name, held, err := makeHeld(root, "a-", hold)
	if err != nil {
		t.Fatal(err)
	}
	shut := filepath.Join(dir, name, "shut")
	if err := os.Mkdir(shut, 0o700); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(shut, "x"), []byte("x"))
	// Runs after Deny's own cleanup, so once the folder can be emptied again.
	t.Cleanup(func() {
		if err := errors.Join(held.Release(), sweepLeft(root)); err != nil {
			t.Errorf("the sweep once the folder can be removed = %v", err)
		}
		if got := namesIn(t, root); len(got) != 0 {
			t.Errorf("once the folder can be removed a sweep left %q", got)
		}
	})
	trusttest.Deny(t, shut) // skipped, saying so, where this account reads it still
	want := []string{name, name + lockSuffix}
	if err := drop(root, name, held); err == nil {
		t.Error("drop of a folder that cannot be emptied = nil, want its error")
	}
	if got := namesIn(t, root); !slices.Equal(got, want) {
		t.Fatalf("after the removal failed the folder holds %q, want %q", got, want)
	}
	if err := root.Mkdir(pendingPrefix+"b-"+tail, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := sweepLeft(root); err == nil {
		t.Error("a sweep of a folder that cannot be emptied = nil, want its error")
	}
	if got := namesIn(t, root); !slices.Equal(got, want) {
		t.Errorf("after the sweep the folder holds %q, want %q alone", got, want)
	}
}

// TestRunsBesideOneAnotherEachKeepTheirFolder: callers that each sweep, make,
// use and remove a folder at once all get one, it is there for as long as each
// holds it, and nothing is left after them. The count is of calls, never time.
//
// Risk: two runs of gragas at once, one of which loses its folder or is refused
// one.
func TestRunsBesideOneAnotherEachKeepTheirFolder(t *testing.T) {
	t.Parallel()
	const callers, uses = 8, 16
	dir := filestest.Private(t)
	root := rootOf(t, dir)
	use := func() error {
		if err := sweepLeft(root); err != nil {
			return err
		}
		name, held, err := makeHeld(root, "store-", hold)
		if err != nil {
			return err
		}
		file := filepath.Join(dir, name, "x")
		err = os.WriteFile(file, []byte("x"), 0o600)
		err = errors.Join(err, sweepLeft(root))
		_, serr := os.Stat(file)
		return errors.Join(err, serr, drop(root, name, held))
	}
	errs := make(chan error, callers)
	for range callers {
		go func() {
			var err error
			for range uses {
				err = errors.Join(err, use())
			}
			errs <- err
		}()
	}
	for range callers {
		if err := <-errs; err != nil {
			t.Errorf("a run beside others = %v", err)
		}
	}
	if err := sweepLeft(root); err != nil {
		t.Fatal(err)
	}
	if got := namesIn(t, root); len(got) != 0 {
		t.Errorf("after every run the folder holds %q", got)
	}
}
