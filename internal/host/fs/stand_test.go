package fs_test

import (
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
)

// TestAStoodFolderIsTheWorkingFolderAlone: Open("") answers the folder Stand
// named, a relative path is read from the process's folder as before it, and a
// file or a folder that is not there changes nothing.
func TestAStoodFolderIsTheWorkingFolderAlone(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tree := &hostfs.Tree{}
	t.Cleanup(func() {
		if err := tree.Close(); err != nil {
			t.Error(err)
		}
	})
	working, err := tree.Open("")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{file, filepath.Join(dir, "none")} {
		if err := tree.Stand(bad); err == nil {
			t.Errorf("Stand(%q) took it", bad)
		}
	}
	if got, err := tree.Open(""); err != nil || got != working {
		t.Errorf("after a refused folder: %q, %v; want %q", got, err, working)
	}

	if err := tree.Stand(dir); err != nil {
		t.Fatal(err)
	}
	named, err := tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tree.Open(""); err != nil || got != named {
		t.Errorf("the working folder: %q, %v; want %q", got, err, named)
	}
	if got, err := tree.Open("."); err != nil || got != working {
		t.Errorf("a relative path: %q, %v; want %q", got, err, working)
	}
}
