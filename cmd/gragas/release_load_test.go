package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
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
// outside the repository. A check in a project pinned to a release reads that
// copy through the same Tree as a folder source, so it reaches the rulebook's
// own words (here, that it holds no rulebook.yaml), not the Tree's refusal of a root
// it did not open.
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
		filestest.WriteFile(t, name, []byte(data))
	}
	// A check reads the journal for an open run first, so the world has a state
	// folder, as every real run does.
	p := world(nil, config.Config{StateDir: filepath.Join(t.TempDir(), "state")})
	// The tree lets go of the folders it opened before they are removed: Windows refuses to remove
	// a folder held open.
	t.Cleanup(func() {
		if err := p.Tree.(*hostfs.Tree).Close(); err != nil {
			t.Errorf("let go of the folders: %v", err)
		}
	})
	p.Remote = cachedRemote{dir: copied, sum: sum}
	_, err := coreapi.CheckProjectAt(t.Context(), p, repo, ".gragas/pin.yaml", coreapi.ProjectAsk{})
	if err == nil || !strings.Contains(err.Error(), "no rulebook.yaml here") {
		t.Errorf("check in a project pinned to a release = %v, want the copy read through the Tree, saying it holds no rulebook.yaml", err)
	}
}
