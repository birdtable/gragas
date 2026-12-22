package fs_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// fileJournalOf is a file journal over a state folder of its own, and the
// Tree whose roots it writes in.
func fileJournalOf(t *testing.T) (hostfs.FileJournal, *hostfs.Tree, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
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

// TestAFileJournalInACarriedFolderMakesNothingThere: a state folder inside a
// root, or inside a folder a clone carries, is refused before anything is
// made there. Risk: a run its author planted rolled back into the root.
// Planted: the control, a state folder of its own, which begins.
func TestAFileJournalInACarriedFolderMakesNothingThere(t *testing.T) {
	t.Parallel()
	tree := newTree(t)
	root := openRoot(t, tree, "a")
	carried := t.TempDir()
	roots := func() ([]string, error) { return []string{carried}, nil }
	for name, dir := range map[string]string{
		"inside the root":        filepath.Join(string(root), "state"),
		"inside a carried clone": filepath.Join(carried, "state"),
	} {
		t.Run(name, func(t *testing.T) {
			j := hostfs.FileJournal{Tree: tree, Dir: dir, Roots: roots}
			_, begun := j.Begin(root, "first", nil)
			_, read := j.Runs(root)
			for call, err := range map[string]error{"Begin": begun, "Runs": read, "Recover": j.Recover(root), "Forget": j.Forget(root, "first")} {
				if !errors.Is(err, port.ErrCarried) {
					t.Errorf("%s = %v, want ErrCarried", call, err)
				}
			}
			if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the refused folder: %v, want nothing made", err)
			}
		})
	}
	c, err := (hostfs.FileJournal{Tree: tree, Dir: filepath.Join(t.TempDir(), "state"), Roots: roots}).Begin(root, "first", nil)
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
	dir := filepath.Join(t.TempDir(), name)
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
