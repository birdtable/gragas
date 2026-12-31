package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestRemoveFileAndRemoveTree holds what os.Remove and os.RemoveAll gave the
// callers: a file goes and a missing one is fs.ErrNotExist; a tree goes whole,
// and a missing tree, or one under a missing folder, is no error.
// Planted failure: the full folder is the plant for removeFile, which must
// refuse it and leave it.
func TestRemoveFileAndRemoveTree(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	tree := filepath.Join(dir, "tree")
	file := filepath.Join(tree, "file")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeFile(tree); err == nil {
		t.Error("removeFile removed a folder that holds a file")
	}
	if err := removeFile(file); err != nil {
		t.Errorf("remove a file: %v", err)
	}
	if err := removeFile(file); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("remove a missing file: %v, want fs.ErrNotExist", err)
	}
	for _, gone := range []string{tree, tree, filepath.Join(tree, "under", "nothing")} {
		if err := removeTree(gone); err != nil {
			t.Errorf("remove the tree %s: %v", gone, err)
		}
	}
	if _, err := os.Stat(tree); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the tree is still there: %v", err)
	}
}
