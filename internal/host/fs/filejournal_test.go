package fs_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// fileJournalOf is a file journal over a state folder of its own, and the
// Tree whose roots it writes in.
func fileJournalOf(t *testing.T) (hostfs.FileJournal, *hostfs.Tree, string) {
	t.Helper()
	dir := filepath.Join(testenv.TempDir(t), "state")
	tree := newTree(t)
	return hostfs.FileJournal{Tree: tree, Dir: dir}, tree, dir
}

func TestTheFileJournalAdapterPassesTheFileJournalSuite(t *testing.T) {
	t.Parallel()
	contracttest.FileJournal(t, func(t *testing.T) contracttest.FileJournalSetup {
		t.Helper()
		j, tree, _ := fileJournalOf(t)
		return contracttest.FileJournalSetup{J: j, T: tree, W: hostfs.Writer{Tree: tree},
			Root: openRoot(t, tree, "a"), Other: openRoot(t, tree, "b")}
	})
}

// TestTheFileJournalKeepsOneFolderARootInTheStateFolder: a run's copies lie
// in the root's own folder of the state folder, named as the root's lock is,
// and the copy a run says it kept holds the old bytes. Risk: a person told
// to copy a file back from a place that does not hold it.
func TestTheFileJournalKeepsOneFolderARootInTheStateFolder(t *testing.T) {
	t.Parallel()
	j, tree, dir := fileJournalOf(t)
	root, other := openRoot(t, tree, "a"), openRoot(t, tree, "b")
	w := hostfs.Writer{Tree: tree}
	if err := w.Replace(root, "a.txt", []byte("old a")); err != nil {
		t.Fatal(err)
	}
	for _, r := range []model.Root{root, other} {
		c, err := j.Begin(r, "first", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Replace("a.txt", []byte("new a"), ""); err != nil {
			t.Fatal(err)
		}
		if err := c.Done(); err != nil {
			t.Fatal(err)
		}
	}
	folders, err := filepath.Glob(filepath.Join(dir, "*.files"))
	if err != nil || len(folders) != 2 {
		t.Fatalf("the state folder holds %v, %v; want a folder for each root", folders, err)
	}
	runs, err := j.Runs(root)
	if err != nil || len(runs) != 1 || len(runs[0].Kept) != 1 {
		t.Fatalf("Runs = %+v, %v", runs, err)
	}
	at := runs[0].Kept[0].At
	if rel, err := filepath.Rel(dir, at); err != nil || !filepath.IsLocal(rel) {
		t.Errorf("the copy is at %s, want it below the state folder %s", at, dir)
	}
	got, err := os.ReadFile(at)
	if err != nil || string(got) != "old a" {
		t.Errorf("the copy holds %q, %v; want the old bytes", got, err)
	}
}

// TestRunsOfARootWithNoJournalAnswerNoneAndMakeNothing: Runs of a root no
// run has begun in answers none, and leaves the state folder as it was, not
// there at all. With the absent journal folder no longer answered first, the
// read makes the state folder and the root's journal folder. Risk: a read,
// cache list or journal list, that writes the folder it lists.
func TestRunsOfARootWithNoJournalAnswerNoneAndMakeNothing(t *testing.T) {
	t.Parallel()
	j, tree, dir := fileJournalOf(t)
	runs, err := j.Runs(openRoot(t, tree, "a"))
	if err != nil || len(runs) != 0 {
		t.Fatalf("Runs = %+v, %v; want none", runs, err)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the state folder %s is there after a read (%v), want it never made", dir, err)
	}
}

// TestAForgetOfNoRunRemovesWhatAStoppedOneLeft: the folder of copies a
// stopped Forget left, of a run the journal lists no more, is removed by a
// Forget of no run, and the copies of an ended run and of the open one stay. A
// folder it cannot remove is an error, and a root with no journal is given
// none. Risk: bytes of a run that no clear removes, or a clear that says it
// removed what it could not.
// Planted: the join of the two refusals read as no run alone, and the absent
// journal made to be looked in.
func TestAForgetOfNoRunRemovesWhatAStoppedOneLeft(t *testing.T) {
	t.Parallel()
	seed := func(t *testing.T) (j hostfs.FileJournal, root model.Root, copies string) {
		t.Helper()
		j, tree, dir := fileJournalOf(t)
		root = openRoot(t, tree, "a")
		if err := (hostfs.Writer{Tree: tree}).Replace(root, "a.txt", []byte("old a")); err != nil {
			t.Fatal(err)
		}
		c, err := j.Begin(root, "ended", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(c.Replace("a.txt", []byte("new a"), ""), c.Done()); err != nil {
			t.Fatal(err)
		}
		folders, err := filepath.Glob(filepath.Join(dir, "*.files"))
		if err != nil || len(folders) != 1 {
			t.Fatalf("the state folder holds %v, %v; want the root's one", folders, err)
		}
		copies = filepath.Join(folders[0], "copies")
		if err := os.MkdirAll(filepath.Join(copies, "stopped", "in"), 0o700); err != nil {
			t.Fatal(err)
		}
		return j, root, copies
	}
	there := func(p string) bool {
		_, err := os.Lstat(p)
		return err == nil
	}
	t.Run("what was left goes and a listed run stays", func(t *testing.T) {
		t.Parallel()
		j, root, copies := seed(t)
		if err := j.Forget(root, ""); err != nil {
			t.Fatal(err)
		}
		if there(filepath.Join(copies, "stopped")) || !there(filepath.Join(copies, "ended")) {
			t.Errorf("the stopped run's copies are there: %v, the ended run's: %v; want the second alone", there(filepath.Join(copies, "stopped")), there(filepath.Join(copies, "ended")))
		}
		if err := j.Forget(root, ""); err != nil {
			t.Errorf("a second Forget of no run = %v, want none left to be no error", err)
		}
	})
	t.Run("what cannot be removed is an error", func(t *testing.T) {
		t.Parallel()
		if !testenv.KeepsModes(t) {
			return
		}
		j, root, copies := seed(t)
		stuck := filepath.Join(copies, "stopped")
		if err := os.Chmod(stuck, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(stuck, 0o700); err != nil {
				t.Error(err)
			}
		})
		if err := j.Forget(root, ""); !errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Forget of no run = %v, want the folder it could not remove and no word of a missing run", err)
		}
	})
	t.Run("a root with no journal is given none", func(t *testing.T) {
		t.Parallel()
		j, tree, dir := fileJournalOf(t)
		if err := j.Forget(openRoot(t, tree, "a"), ""); err != nil {
			t.Fatal(err)
		}
		if there(dir) {
			t.Errorf("the state folder %s was made", dir)
		}
	})
}

// TestWhatAForgetOfNoRunSaysPastThatIsKept holds pastNoRun to the forms
// go-files' Forget ends in: the word that no run is there goes, and a folder
// not removed, a lock not let go and an error of another form stay, though
// each matches fs.ErrNotExist itself. Risk: a clear that ends done over an
// error it had.
func TestWhatAForgetOfNoRunSaysPastThatIsKept(t *testing.T) {
	t.Parallel()
	folder := &fs.PathError{Op: "remove", Path: "copies/x", Err: fs.ErrNotExist}
	release := &fs.PathError{Op: "unlock", Path: "lock", Err: fs.ErrNotExist}
	noRun := func(sweep error) error {
		return fmt.Errorf("journal: no run %q: %w", "", errors.Join(fs.ErrNotExist, sweep))
	}
	for name, c := range map[string]struct {
		err  error
		want []error
	}{
		"nothing left":                 {errors.Join(noRun(nil), nil), nil},
		"nothing left, no outer join":  {noRun(nil), nil},
		"a folder not removed":         {errors.Join(noRun(folder), nil), []error{folder}},
		"a lock not let go":            {errors.Join(noRun(nil), release), []error{release}},
		"both":                         {errors.Join(noRun(folder), release), []error{folder, release}},
		"a journal that is not read":   {errors.Join(folder, release), []error{folder, release}},
		"an error of another form":     {folder, []error{folder}},
		"another form, wrapped by one": {fmt.Errorf("take: %w", folder), []error{folder}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := hostfs.PastNoRun(c.err)
			if (got == nil) != (c.want == nil) {
				t.Fatalf("past no run = %v, want %v", got, c.want)
			}
			for _, w := range c.want {
				if !errors.Is(got, w) {
					t.Errorf("past no run = %v, want it to hold %v", got, w)
				}
			}
		})
	}
}

// TestAFileJournalInACarriedFolderMakesNothingThere: a state folder inside a
// root, or inside a folder a clone carries, is refused before anything is
// made there. Risk: a run its author planted rolled back into the root.
// Planted: the control, a state folder of its own, which begins.
func TestAFileJournalInACarriedFolderMakesNothingThere(t *testing.T) {
	t.Parallel()
	tree := newTree(t)
	root := openRoot(t, tree, "a")
	carried := testenv.TempDir(t)
	roots := func() ([]string, error) { return []string{carried}, nil }
	for name, dir := range map[string]string{
		"inside the root":        filepath.Join(string(root), "state"),
		"inside a carried clone": filepath.Join(carried, "state"),
	} {
		t.Run(name, func(t *testing.T) {
			j := hostfs.FileJournal{Tree: tree, Dir: dir, Roots: roots}
			_, begun := j.Begin(root, "first", nil)
			_, read := j.Runs(root)
			for call, err := range map[string]error{"Begin": begun, "Runs": read, "Recover": j.Recover(root), "Forget": j.Forget(root, "first"), "Forget of no run": j.Forget(root, "")} {
				if !errors.Is(err, port.ErrCarried) {
					t.Errorf("%s = %v, want ErrCarried", call, err)
				}
			}
			if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the refused folder: %v, want nothing made", err)
			}
		})
	}
	c, err := (hostfs.FileJournal{Tree: tree, Dir: filepath.Join(testenv.TempDir(t), "state"), Roots: roots}).Begin(root, "first", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Done(); err != nil {
		t.Fatal(err)
	}
}

// openRoot makes and opens a folder for a file journal to keep runs of.
func openRoot(t *testing.T, tree *hostfs.Tree, name string) model.Root {
	t.Helper()
	dir := filepath.Join(testenv.TempDir(t), name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	root, err := tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// beginAndEnd begins a run on root and ends it at once, for a test of what
// the state folder lets a journal do.
func beginAndEnd(j hostfs.FileJournal, root model.Root) error {
	c, err := j.Begin(root, "run-1", nil)
	if err != nil {
		return err
	}
	return c.Done()
}
