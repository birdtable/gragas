package fs_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestAFolderInTheViewGivesNoMoreNamesThanItIsAsked: on a real disk, which
// answers a folder's names in parts, a reader that asks for 10,001 names is
// given all of a folder of 10,000 and the end, and 10,001 of a folder that
// holds more, so it can tell the two apart and stops there.
//
// Risk: a folder read short is taken for the whole of it, or a large one is read
// without end. Planted: the count asked for left out.
func TestAFolderInTheViewGivesNoMoreNamesThanItIsAsked(t *testing.T) {
	t.Parallel()
	const ask = 10_001
	for _, c := range []struct {
		holds, given int
		end          bool
	}{{10_000, 10_000, true}, {10_003, ask, false}} {
		dir := testenv.TempDir(t)
		for i := range c.holds {
			if err := os.MkdirAll(filepath.Join(dir, "many", fmt.Sprintf("n%05d", i)), 0o750); err != nil {
				t.Fatal(err)
			}
		}
		given, end := askFolder(t, dir, "many", ask)
		if given != c.given || end != c.end {
			t.Errorf("a folder of %d names gave %d, its end %t; want %d, %t", c.holds, given, end, c.given, c.end)
		}
	}
}

// askFolder is how many names the folder at sub of dir gives a reader that wants
// ask in all, and whether it came to the end before that.
func askFolder(t *testing.T, dir, sub string, ask int) (given int, end bool) {
	t.Helper()
	tr := newTree(t)
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := tr.OpenIn(root, sub)
	if err != nil {
		t.Fatal(err)
	}
	view, err := tr.FS(folder)
	if err != nil {
		t.Fatal(err)
	}
	f, err := view.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	}()
	list, ok := f.(fs.ReadDirFile)
	if !ok {
		t.Fatalf("the view's folder is a %T, want one that lists its names", f)
	}
	for given < ask {
		entries, err := list.ReadDir(ask - given)
		given += len(entries)
		if errors.Is(err, io.EOF) {
			return given, true
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return given, false
}
