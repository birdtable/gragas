package trust

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The modes of the helper process, its first argument; the next is the folder
// it works in.
const (
	lockAndBeKilled = "lock-and-be-killed"
	makeAndBeKilled = "make-and-be-killed"
	useAndBeKilled  = "use-and-be-killed"
	useAndFail      = "use-and-fail" // the planted child
	sweepBeside     = "sweep-beside"
)

// tail is a random tail as randomTail writes one.
const tail = "0123456789abcdef"

// TestTheHelperRunsOnlyWhenRerun is a second gragas, run only as a child of
// configtest.Rerun: it takes a lock, makes its folder and fills it, and is
// killed after the step its mode names by the system's kill, which nothing
// catches, or it sweeps beside its parent; the planted child fails by itself
// once its folder is filled. In a run of the tests it does nothing.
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
	case lockAndBeKilled, makeAndBeKilled, useAndBeKilled, useAndFail:
		name, _, err := makeHeld(root, "store-", func(root *os.Root, name string) (*lock.Lock, error) {
			if args[0] == lockAndBeKilled { // hold's first step alone
				return lock.TakeIn(root, name+lockSuffix, "")
			}
			return hold(root, name)
		})
		if err != nil {
			t.Fatal(err)
		}
		if args[0] == useAndBeKilled || args[0] == useAndFail {
			fill(t, filepath.Join(args[1], name))
		}
		if args[0] == useAndFail {
			t.Fatal("planted: the child fails by itself")
		}
		configtest.KillSelf(t)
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
	root := configtest.Root(t, dir)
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

// TestWhatAKilledRunLeftIsTakenAwayByTheNextRun: a second process is killed
// after each step of a folder's life: its lock taken, the folder made, the
// folder filled, a read-only folder in it. The lock file is there after each
// kill, and the next sweep takes it and the folder.
// Planted, a row of its own: a child that fails by itself is not a killed one.
//
// Risk: each killed run leaves a whole database file in the temp folder for
// good, so the disk fills.
func TestWhatAKilledRunLeftIsTakenAwayByTheNextRun(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, mode string
		folder     bool   // the folder is there after the kill
		holds      string // a file in it, or ""
	}{
		{name: "after its lock was taken", mode: lockAndBeKilled},
		{name: "after its folder was made", mode: makeAndBeKilled, folder: true},
		{name: "after its folder was filled", mode: useAndBeKilled, folder: true, holds: "mod/x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := filestest.Private(t)
			root := rootOf(t, dir)
			if code, out, err := configtest.Rerun(t.Context(), tt.mode, dir); !configtest.Killed(out) {
				t.Fatalf("the owner was not killed: exit %d, %v\n%s", code, err, out)
			}
			left := namesIn(t, root)
			if len(left) == 0 {
				t.Fatal("the killed owner left nothing")
			}
			name, ok := strings.CutSuffix(left[len(left)-1], lockSuffix)
			want := []string{name + lockSuffix}
			if tt.folder {
				want = []string{name, name + lockSuffix}
			}
			if !ok || !isFresh(name) || !slices.Equal(left, want) {
				t.Fatalf("the killed owner left %q, want %q", left, want)
			}
			if _, err := os.Stat(filepath.Join(dir, name, filepath.FromSlash(tt.holds))); tt.holds != "" && err != nil {
				t.Fatalf("the killed owner's folder was not filled: %v", err)
			}
			if err := sweepLeft(root); err != nil {
				t.Fatalf("sweepLeft = %v", err)
			}
			if got := namesIn(t, root); len(got) != 0 {
				t.Errorf("a sweep after the owner was killed left %q", got)
			}
		})
	}
	t.Run("a child that failed by itself", func(t *testing.T) {
		t.Parallel()
		dir := filestest.Private(t)
		root := rootOf(t, dir)
		code, out, err := configtest.Rerun(t.Context(), useAndFail, dir)
		if code != 1 || configtest.Killed(out) {
			t.Errorf("a child that failed by itself: exit %d, %v, taken for killed %v\n%s", code, err, configtest.Killed(out), out)
		}
		// its read-only folder would stop the removal of dir
		if err := sweepLeft(root); err != nil {
			t.Fatalf("sweepLeft = %v", err)
		}
	})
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
	if err := drop(root, name, held.Release); err != nil {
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
	one, removeOne, err := FreshFolder(nil, nil, "gragas-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := removeOne(); err != nil {
			t.Error(err)
		}
	})
	// the account's work folder, which parallel tests hold too: it is not looked at
	_, work, err := accountRoot(workApp, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := work.Close(); err != nil {
			t.Error(err)
		}
	})
	if l, err := lock.TakeIn(work, filepath.Base(one)+lockSuffix, ""); !lock.IsHeld(err) {
		t.Errorf("the lock of the folder FreshFolder answered: %v, want it held", errors.Join(err, l.Release()))
	}
	left, killed, err := makeHeld(work, "gragas-test-", hold)
	if err != nil {
		t.Fatal(err)
	}
	if err := killed.Release(); err != nil { // as the system lets a killed run's go
		t.Fatal(err)
	}
	_, removeTwo, err := FreshFolder(nil, nil, "gragas-test-")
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

// TestASweepTakesOnlyWhatAKilledRunLeft: a folder whose lock is free, and a
// lock file whose folder is gone, are taken. What gragas did not
// make stays, and so does a folder with no lock file, which nothing says is
// done with, and a link at a name a sweep takes, with what it
// points at.
//
// Risk: a sweep that removes a folder mid-run, or one led
// out of the temp folder by a link.
func TestASweepTakesOnlyWhatAKilledRunLeft(t *testing.T) {
	t.Parallel()
	dir, outside := filestest.Private(t), t.TempDir()
	root := rootOf(t, dir)
	filestest.WriteFile(t, filepath.Join(outside, "keep"), []byte("x"))
	stay := []string{"copy-" + tail, "notes", "run-1.lock"}
	for _, n := range []string{"copy-" + tail, "notes", "store-" + tail} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"run-1.lock", "held-" + tail + lockSuffix, "store-" + tail + lockSuffix} {
		filestest.WriteFile(t, filepath.Join(dir, n), nil)
	}
	if err := sweepLeft(root); err != nil {
		t.Fatalf("sweepLeft = %v", err)
	}
	if got := namesIn(t, root); !slices.Equal(got, stay) {
		t.Errorf("after a sweep the folder holds %q, want %q", got, stay)
	}
	link := "link-" + tail + lockSuffix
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

// TestASweepAtEachStepOfAMakeTakesNothing: a sweep just before each take of a
// folder's lock and one just after it, at every try there is, cost the caller
// nothing: the first try answers a folder, it is there with its lock file, and
// nothing else is. No run ever sees the folder of a live run with its lock free.
//
// Risk: a load refused, when nothing is wrong, because other runs of gragas
// started at the same moment, each of their sweeps in the way of one try.
func TestASweepAtEachStepOfAMakeTakesNothing(t *testing.T) {
	t.Parallel()
	root := rootOf(t, filestest.Private(t))
	sweep := func() {
		if err := sweepLeft(root); err != nil {
			t.Errorf("sweepLeft = %v", err)
		}
	}
	tries := 0
	name, held, err := makeHeld(root, "store-", func(root *os.Root, name string) (*lock.Lock, error) {
		tries++
		sweep()
		held, err := hold(root, name)
		sweep()
		return held, err
	})
	if err != nil || tries != 1 {
		t.Fatalf("makeHeld with a sweep at each step = %v after %d tries, want a folder at the first", err, tries)
	}
	if got, want := namesIn(t, root), []string{name, name + lockSuffix}; !slices.Equal(got, want) {
		t.Errorf("the folder holds %q, want %q", got, want)
	}
	if err := drop(root, name, held.Release); err != nil {
		t.Fatal(err)
	}
}

// TestANameWhoseLockIsHeldElsewhereIsPassedOver: a sweep that locks a new lock
// file before its run does costs that name alone: no folder is made under it,
// the lock's refusal is answered, and another name is tried. Where every name
// is taken so, the refusal is the caller's, and no folder is left.
//
// Risk: a folder made under a lock another run holds, which that run removes.
func TestANameWhoseLockIsHeldElsewhereIsPassedOver(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		lost int // how many tries a sweep wins
		want int // how many tries there are
	}{
		{name: "the first", lost: 1, want: 2},
		{name: "every one", lost: makeTries, want: makeTries},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := rootOf(t, filestest.Private(t))
			tries := 0
			name, held, err := makeHeld(root, "store-", func(root *os.Root, name string) (*lock.Lock, error) {
				if tries++; tries > tt.lost {
					return hold(root, name)
				}
				other, err := lock.TakeIn(root, name+lockSuffix, "")
				if err != nil {
					t.Fatal(err)
				}
				held, err := hold(root, name)
				if got, want := namesIn(t, root), []string{name + lockSuffix}; !slices.Equal(got, want) {
					t.Errorf("beside a sweep that holds the lock the folder holds %q, want %q", got, want)
				}
				if err := drop(root, name, other.Release); err != nil {
					t.Error(err)
				}
				return held, err
			})
			if tries != tt.want {
				t.Errorf("makeHeld = %v after %d tries, want %d", err, tries, tt.want)
			}
			if tt.lost < makeTries {
				if err != nil {
					t.Fatalf("makeHeld = %v, want a folder at the next name", err)
				}
				if err := drop(root, name, held.Release); err != nil {
					t.Error(err)
				}
			} else if !lock.IsHeld(err) {
				t.Errorf("makeHeld with every name taken = %s, %v, want the lock's refusal", name, err)
			}
			if got := namesIn(t, root); len(got) != 0 {
				t.Errorf("after it the folder holds %q", got)
			}
		})
	}
}

// TestAVolumeWithNoFileLocksIsNamedInTheRefusal: where no lock can be taken
// the refusal names the temp folder, says that its volume must support file
// locks, and carries the system's answer; where the folder could not be made
// it says nothing of locks.
//
// Risk: every load of the store refused, and no word of which folder to move.
func TestAVolumeWithNoFileLocksIsNamedInTheRefusal(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		err   error
		locks bool // whether the refusal speaks of locks
	}{
		{name: "no lock", err: &noLock{name: "store-1", err: errors.ErrUnsupported}, locks: true},
		{name: "no folder", err: fmt.Errorf("make fresh folder store-1: %w", fs.ErrPermission)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			parent := filestest.Private(t)
			root := configtest.Root(t, parent)
			dir, _, err := freshIn(parent, root, "store-", func(*os.Root, string) (*lock.Lock, error) { return nil, tt.err })
			if err == nil || !errors.Is(err, tt.err) {
				t.Fatalf("freshIn = %q, %v, want a refusal that carries %v", dir, err, tt.err)
			}
			said := strings.Contains(err.Error(), "in the temp folder "+parent+": put the temp folder on a volume that supports file locks")
			if said != tt.locks {
				t.Errorf("the refusal is %q: it names the temp folder and its volume's locks = %t, want %t", err, said, tt.locks)
			}
		})
	}
}

// TestARunThatWinsALockAsItIsLetGoKeepsItsLockFile: another run takes the lock
// of the name the moment a removal lets it go, and makes the folder. The
// removal ends with no error and leaves that run its folder and its lock file,
// held, so the next sweep takes neither.
//
// Risk: a live run's folder with no lock file beside it, which the next sweep
// that listed the file before locks anew, and removes.
func TestARunThatWinsALockAsItIsLetGoKeepsItsLockFile(t *testing.T) {
	t.Parallel()
	root := rootOf(t, filestest.Private(t))
	name, held, err := makeHeld(root, "store-", hold)
	if err != nil {
		t.Fatal(err)
	}
	var other *lock.Lock
	err = drop(root, name, func() error {
		if err := held.Release(); err != nil {
			return err
		}
		var err error
		other, err = hold(root, name)
		return err
	})
	if err != nil {
		t.Fatalf("drop with another run at the lock as it is let go = %v", err)
	}
	if err := takeAway(root, name); err != nil {
		t.Errorf("takeAway = %v", err)
	}
	if got, want := namesIn(t, root), []string{name, name + lockSuffix}; !slices.Equal(got, want) {
		t.Errorf("the folder holds %q, want the other run's %q", got, want)
	}
	if err := drop(root, name, other.Release); err != nil {
		t.Error(err)
	}
	if got := namesIn(t, root); len(got) != 0 {
		t.Errorf("after the other run's removal the folder holds %q", got)
	}
}

// TestALockFileThatCannotBeRemovedIsNoErrorOnceItsFolderIsGone: a system
// refuses both removals of the lock file, the one under the lock and the one
// after it, as Windows does while another run's sweep is taking the same file.
// The folder is gone and the lock let go, so the removal ends with no error,
// and the next sweep takes the lock file. A lock that cannot be let go is
// still the caller's error.
//
// Risk: a command whose work succeeded ends in an error about a lock file in
// the temp folder.
func TestALockFileThatCannotBeRemovedIsNoErrorOnceItsFolderIsGone(t *testing.T) {
	t.Parallel()
	refuse := func(string) error { return fs.ErrPermission }
	for _, tt := range []struct {
		name string
		said error // what the removal after the lock is let go answers
	}{
		{name: "denied", said: fs.ErrPermission},
		{name: "already gone", said: fs.ErrNotExist},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := rootOf(t, filestest.Private(t))
			name, held, err := makeHeld(root, "store-", hold)
			if err != nil {
				t.Fatal(err)
			}
			if err := dropBy(root, name, held.Release, refuse, func(string) error { return tt.said }); err != nil {
				t.Errorf("the removal with its lock file refused = %v, want no error", err)
			}
			if got, want := namesIn(t, root), []string{name + lockSuffix}; !slices.Equal(got, want) {
				t.Errorf("after it the folder holds %q, want %q", got, want)
			}
			if err := sweepLeft(root); err != nil {
				t.Fatalf("sweepLeft = %v", err)
			}
			if got := namesIn(t, root); len(got) != 0 {
				t.Errorf("the next sweep left %q", got)
			}
		})
	}
	t.Run("a lock not let go is an error", func(t *testing.T) {
		t.Parallel()
		root := rootOf(t, filestest.Private(t))
		name, held, err := makeHeld(root, "store-", hold)
		if err != nil {
			t.Fatal(err)
		}
		kept := errors.New("the lock stays")
		err = dropBy(root, name, func() error { return errors.Join(held.Release(), kept) }, refuse, refuse)
		if !errors.Is(err, kept) {
			t.Errorf("the removal whose lock is not let go = %v, want %v", err, kept)
		}
	})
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
	if err := drop(root, name, held.Release); err == nil {
		t.Error("drop of a folder that cannot be emptied = nil, want its error")
	}
	if got := namesIn(t, root); !slices.Equal(got, want) {
		t.Fatalf("after the removal failed the folder holds %q, want %q", got, want)
	}
	if err := root.Mkdir("b-"+tail, 0o700); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(dir, "b-"+tail+lockSuffix), nil)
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
		return errors.Join(err, serr, drop(root, name, held.Release))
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
