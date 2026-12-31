package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// cachedMedium is a Medium whose releases cache holds one copy, at dir. Every
// other call is NoMedium's.
type cachedMedium struct {
	root.NoMedium
	dir string
}

func (c cachedMedium) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{Root: model.Root(c.dir)}, nil
}

// cachedRemote is a Remote that sums the copy as sum. Every other call is
// NoRemote's.
type cachedRemote struct {
	root.NoRemote
	sum string
}

func (c cachedRemote) Sum(context.Context, model.Root) (string, error) { return c.sum, nil }

func (c cachedRemote) SumFiles(_ context.Context, root model.Root) (model.TreeSum, error) {
	// the digest of each file the copy holds, which it is read by: the
	// SHA-256 of parts.yaml as the test below writes it
	return model.TreeSum{Root: root, Fingerprint: c.sum, Files: map[string]string{"parts.yaml": "47543df387a113b6b3f854d65687fe872d007d7ad7cb4c4bf8ae5fc70380da4b"}}, nil
}

// TestAPinnedReleaseIsReadThroughTheRealTree: the real Tree reads only a root
// it opened, and the copy the Medium names is a folder of the releases cache,
// outside the repository. A check in a project pinned to a release reads that
// copy through the same Tree as a folder source, so it reaches the rulebook's
// own words (here, that it holds no rulebook.json), not the Tree's refusal of a root
// it did not open.
func TestAPinnedReleaseIsReadThroughTheRealTree(t *testing.T) {
	t.Parallel()
	repo, copied := testenv.TempDir(t), testenv.TempDir(t)
	sum := "t2:" + strings.Repeat("0", 64)
	pin := onePin(`"name":"rulebook","source":"https://example.com/rulebook.git","version":"1.0.0"`, `"part:base"`)
	lock := `{"format":5,"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},"rulebooks":[{"commit":"","files":[],"fingerprint":"` + sum + `","package":"","plugins":[],"release":"rulebook","version":"1.0.0"}],"tools":[],"written":[]}` + "\n"
	for name, data := range map[string]string{
		filepath.Join(repo, ".git", "HEAD"):         "ref: refs/heads/main\n",
		filepath.Join(repo, ".gragas", "pin.json"):  pin,
		filepath.Join(repo, ".gragas", "lock.json"): lock,
		filepath.Join(copied, "parts.yaml"):         "layers: []\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, name, []byte(data))
	}
	// A check reads the journal for an open run first, so the world has a state
	// folder, as every real run does.
	p := testWorld(t, nil, config.Config{StateDir: filepath.Join(testenv.TempDir(t), "state")})
	// The tree lets go of the folders it opened before they are removed: Windows refuses to remove
	// a folder held open.
	p.Medium = cachedMedium{dir: copied}
	p.Remote = cachedRemote{sum: sum}
	_, err := coreapi.CheckProjectAt(t.Context(), p, repo, ".gragas/pin.json", coreapi.ProjectAsk{Files: coreapi.ProjectNames{Lock: ".gragas/lock.json"}})
	if err == nil || !strings.Contains(err.Error(), "holds no rulebook.json") {
		t.Errorf("check in a project pinned to a release = %v, want the copy read through the Tree, saying it holds no rulebook.json", err)
	}
}
