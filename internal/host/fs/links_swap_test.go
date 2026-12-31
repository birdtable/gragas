package fs_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// linkedCheckout is a checkout with .git and a real history.jsonl, opened,
// and what .git holds.
func linkedCheckout(t *testing.T) (dir string, tr *hostfs.Tree, root model.Root, before map[string][]byte) {
	t.Helper()
	dir = testenv.TempDir(t)
	before = dotGit(t, dir)
	write(t, dir, map[string]string{"history.jsonl": "{\"n\":1}\n"})
	tr = newTree(t)
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, tr, root, before
}

// swapIn is the seam that puts a link to .git/config in place of path's
// file between the walk and the open, once.
func swapIn(t *testing.T, dir string) func(string) {
	t.Helper()
	done := false
	return func(p string) {
		if done || p != "history.jsonl" {
			return
		}
		done = true
		full := filepath.Join(dir, "history.jsonl")
		if err := os.Remove(full); err != nil {
			t.Fatal(err)
		}
		testenv.Link(t, filepath.Join(".git", "config"), full)
	}
}

// TestALinkSwappedInAfterTheWalkIsRefused: the last component, a file when
// the walk passes it, is a link to .git/config when Read opens it, and
// the open is refused before a byte moves. The control is the same seam doing nothing.
func TestALinkSwappedInAfterTheWalkIsRefused(t *testing.T) {
	t.Parallel()
	for _, swap := range []bool{true, false} {
		dir, tr, root, before := linkedCheckout(t)
		if swap {
			hostfs.WithOpening(tr, swapIn(t, dir))
		}
		got, err := tr.Read(root, "history.jsonl")
		switch {
		case swap && (!errors.Is(err, port.ErrOutside) || got != nil):
			t.Errorf("Read of a file swapped for a link after the walk = %q, %v, want ErrOutside", got, err)
		case !swap && (err != nil || string(got) != "{\"n\":1}\n"):
			t.Errorf("the control: Read = %q, %v", got, err)
		}
		if after := snapshot(t, filepath.Join(dir, ".git")); !equalTrees(before, after) {
			t.Errorf("swap=%v: Read changed .git: %q", swap, after)
		}
	}
}

// TestAnAppendToAHardLinkIsRefused: history.jsonl is a second name of
// .git/config, which no walk sees, and an append to it through the file
// journal's change, the one append path, is refused as outside, the run
// rolled back with .git unchanged. The control is a replace in a run of its
// own, which gives the path a new file and leaves the other name as it was,
// and an append in a third run once the path has one name.
func TestAnAppendToAHardLinkIsRefused(t *testing.T) {
	t.Parallel()
	j, tr, _ := fileJournalOf(t)
	dir := testenv.TempDir(t)
	before := dotGit(t, dir)
	if err := os.Link(filepath.Join(dir, ".git", "config"), filepath.Join(dir, "history.jsonl")); err != nil {
		t.Fatal(err)
	}
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string, do func(c port.FileChange) error) error {
		t.Helper()
		c, err := j.Begin(root, name, nil)
		if err != nil {
			t.Fatalf("begin %s: %v", name, err)
		}
		if err := do(c); err != nil {
			if rb := c.RollBack(); rb != nil {
				t.Errorf("roll back %s: %v", name, rb)
			}
			return err
		}
		return c.Done()
	}
	appendLine := func(c port.FileChange) error { return c.Append("history.jsonl", []byte("{\"who\":\"x\"}\n")) }
	if err := run("append-linked", appendLine); !errors.Is(err, port.ErrOutside) {
		t.Errorf("an append to a hard link of .git/config = %v, want ErrOutside", err)
	}
	if after := snapshot(t, filepath.Join(dir, ".git")); !equalTrees(before, after) {
		t.Errorf("the refused append changed .git: %q", after)
	}
	if err := run("replace", func(c port.FileChange) error { return c.Replace("history.jsonl", []byte("new\n"), "") }); err != nil {
		t.Errorf("the control: a replace of the hard link = %v", err)
	}
	if after := snapshot(t, filepath.Join(dir, ".git")); !equalTrees(before, after) {
		t.Errorf("the replace changed .git: %q", after)
	}
	if err := run("append-one-name", appendLine); err != nil {
		t.Errorf("the control: an append once the path has one name = %v", err)
	}
}

func link(t *testing.T, target, at string) {
	t.Helper()
	testenv.Link(t, target, at)
}
