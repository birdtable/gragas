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
	dir = t.TempDir()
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

func link(t *testing.T, target, at string) {
	t.Helper()
	testenv.Link(t, target, at)
}
