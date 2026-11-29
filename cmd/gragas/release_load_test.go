package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/core/project"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// cachedRemote is a Remote whose releases cache holds one copy, at dir, with
// the tree sum sum. Every other call is NoRemote's.
type cachedRemote struct {
	root.NoRemote
	dir, sum string
}

func (c cachedRemote) Fetched(context.Context, string, string) (model.Root, error) {
	return model.Root(c.dir), nil
}

func (c cachedRemote) Sum(context.Context, model.Root) (string, error) { return c.sum, nil }

// TestAPinnedReleaseIsReadThroughTheRealTree: the real Tree reads only a root
// it opened, and the copy the Remote names is a folder of the releases cache,
// outside the repository. Load opens it, so the rulebook it answers is read
// through the same Tree as a folder source is.
func TestAPinnedReleaseIsReadThroughTheRealTree(t *testing.T) {
	t.Parallel()
	repo, copied := t.TempDir(), t.TempDir()
	sum := "t2:" + strings.Repeat("0", 64)
	pin := "rulebook: rulebook\nsource: https://example.com/rulebook.git\nparts: [base]\nformat: 2\nversion: 1.0.0\ncontent_hash: " + sum + "\n"
	for name, data := range map[string]string{
		filepath.Join(repo, ".git", "HEAD"):        "ref: refs/heads/main\n",
		filepath.Join(repo, ".gragas", "pin.yaml"): pin,
		filepath.Join(copied, "parts.yaml"):        "layers: []\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tree := &hostfs.Tree{}
	t.Cleanup(func() {
		if err := tree.Close(); err != nil {
			t.Errorf("let go of the folders: %v", err)
		}
	})
	got, err := project.Load(t.Context(), tree, cachedRemote{dir: copied, sum: sum}, repo, ".gragas/pin.yaml")
	if err != nil {
		t.Fatalf("Load = %v", err)
	}
	if data, err := tree.Read(got.Rulebook, "parts.yaml"); err != nil || string(data) != "layers: []\n" {
		t.Errorf("Read of the release's parts.yaml = %q, %v", data, err)
	}
}
