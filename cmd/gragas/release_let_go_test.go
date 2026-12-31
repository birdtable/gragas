package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReleaseFetchedAgainIsLetGoOfBeforeItIsReplaced: the program's own tree
// and release cache, and a folder source fetched twice with the placed folder
// opened in between, as a load opens it. Two things, each proved by another
// system. Windows does not remove a folder held open, so there the second
// fetch fails. Every system: after it the tree holds no root at the folder.
func TestAReleaseFetchedAgainIsLetGoOfBeforeItIsReplaced(t *testing.T) {
	t.Parallel()
	source := testenv.TempDir(t)
	writeFiles(t, source, map[string]string{"1.2.3/bundle.json": "{}"})
	cache, err := filepath.EvalSymlinks(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{CacheDir: cache, StateDir: filepath.Join(testenv.TempDir(t), "state")}
	cfg.Settings.Programs.Git = configtest.Git(t)
	tree := newTree(t)
	t.Cleanup(func() {
		if err := tree.Close(); err != nil {
			t.Errorf("close the tree: %v", err)
		}
	})
	medium, err := mediumFor(cfg, tree, nil)("fetch")
	if err != nil {
		t.Fatal(err)
	}
	first, err := medium.Release(t.Context(), source, "1.2.3")
	if err != nil {
		t.Fatalf("the first fetch: %v", err)
	}
	held, err := tree.Open(string(first.Root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := medium.Release(t.Context(), source, "1.2.3"); err != nil {
		t.Fatalf("the second fetch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.FromSlash(string(first.Root)), "bundle.json")); err != nil {
		t.Fatalf("the second fetch did not place the release again: %v", err)
	}
	// a root the tree still holds answers for the folder that is gone
	if _, err := tree.Stat(model.Root(held), "bundle.json"); err == nil || !strings.Contains(err.Error(), "not opened") {
		t.Errorf("the tree still holds %s after it was replaced: %v", held, err)
	}
}
