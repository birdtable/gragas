package coreapi

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	aboveBuilt = ".gragas/presets/tsc/tsconfig.json"
	aboveOwn   = ".gragas/presets/tsc/settings.json"
	aboveText  = "{\n  \"a\": 1\n}\n"
)

// silentRunner answers no file, as a host's read of an empty folder would.
type silentRunner struct{ port.StepRunner }

func (silentRunner) Run(context.Context, int, int, plugin.Step) (plugin.Result, error) {
	return plugin.Result{}, nil
}

// aboveRead runs one read step for the config pkg/a/tsconfig.json of a tool
// that extends files, and answers the scratch folder.
func aboveRead(t *testing.T, glob string, names bool, change func(*aboveConfig)) (plugin.Result, port.Tree, error) {
	t.Helper()
	files := map[string]string{
		"pkg/a/tsconfig.json": "{}", "pkg/a/near.json": "near", "tsconfig.base.json": "base",
		"Case.json": "c", "tsconfig.base": "bare", "pkg/b/tsconfig.json": "b", "packages/tsconfig/base.json": "shared",
		"x.json": "x", "x/inner.json": "i", "base.js": "js", "changed.json": "y",
		".env": "secret", "untracked.json": "u", "pkg/linked.json": "l", "second.json": "s",
		aboveBuilt: strings.ReplaceAll(aboveText, "\n", "\r\n"), aboveOwn: "{}",
		".gragas/presets/tsc/strict.json": "changed", ".gragas/presets/tsc/x.js": "js", ".gragas/presets/eslint/e.json": "{}",
		".gragas/lock.json": "{}", "packages/b/.gragas/presets/tsc/tsconfig.json": "{}", "pkg/g/.git/c.json": "{}",
		"node_modules/x/x.json": "n", "node_modules/z/z.json": "n",
		"packages/b/.gragas/untracked.json": "u", ".gragas/presets/tsc/untracked.json": "u", "pkg/b/untracked.json": "u", "pkg/b/linked.json": "l", "pkg/b/base.txt": "t",
		"pkg/s/c.json": "s",
	}
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", files)
	var tracked []string
	index := map[string]string{}
	for f, data := range files {
		if path.Base(f) != "untracked.json" && f != "node_modules/x/x.json" && !strings.HasPrefix(f, "pkg/s/") {
			tracked = append(tracked, f)
			index[f] = data
		}
	}
	w.Link(root, "linked.json", "pkg/linked.json")
	tracked = append(tracked, "linked.json")
	index["linked.json"] = "l"
	w.Track(root, tracked...)
	w.Link(root, "pkg/b/linked.json", "pkg/linked.json")
	w.SeedRepo(root, porttest.Repo{Index: index, IndexSubmodules: map[string]string{"pkg/s": strings.Repeat("ab", 20)}})
	w.Name(root, "second.json", "other.json")
	w.Seed("/scratch", nil)
	ports := w.Ports()
	above := &aboveConfig{tool: "tsc", resolveFrom: "node_modules", exts: []string{".json", ".js"}, locked: func() (map[string]string, error) {
		return map[string]string{
			aboveBuilt:                        digest.Prefixed([]byte(aboveText)),
			".gragas/presets/tsc/strict.json": digest.Prefixed([]byte("as built")),
			".gragas/presets/tsc/x.js":        digest.Prefixed([]byte("js")),
		}, nil
	}}
	if change != nil {
		change(above)
	}
	c := closing{StepRunner: silentRunner{}, tree: ports.Tree, writer: ports.Writer, root: root, dir: "pkg/a", scratch: "/scratch", above: above,
		history: func() (port.History, error) { return ports.History, nil }}
	res, err := c.Run(t.Context(), 1, 1, plugin.Step{Read: &plugin.Read{Glob: glob, Names: &names}})
	return res, ports.Tree, err
}

// TestAReadAboveTheConfigIsGivenByName: a file above the config's folder that a
// step names in full, and the tool's built file by the lock's digest, lie in
// the scratch folder at their own paths. A folder of the name, and a name
// where nothing stands, give nothing and end nothing.
// Planted: the outside branch left out (every given line red).
func TestAReadAboveTheConfigIsGivenByName(t *testing.T) {
	t.Parallel()
	for glob, want := range map[string]string{
		"tsconfig.base.json": "base",
		"x.json":             "x",
		aboveBuilt:           strings.ReplaceAll(aboveText, "\n", "\r\n"),
		"pkg/a/near.json":    "near",
		// in packages beside the config's folder
		"pkg/b/tsconfig.json":         "b",
		"packages/tsconfig/base.json": "shared",
	} {
		_, tree, err := aboveRead(t, glob, false, nil)
		if got, rerr := tree.Read(model.Root("/scratch"), glob); err != nil || rerr != nil || string(got) != want {
			t.Errorf("%s: read = %v, scratch = %q, %v, want %q", glob, err, got, rerr, want)
		}
	}
	for _, glob := range []string{"x", "nothing.json"} {
		if _, _, err := aboveRead(t, glob, false, nil); err != nil {
			t.Errorf("%s: read = %v, want nothing given and no error", glob, err)
		}
	}
}

// TestAReadAboveTheConfigIsRefusedWithItsReason: each file that stands and is
// not given ends the read with the true reason, and is not in the scratch
// folder.
// Planted: the refusals left out (every line red); the .gragas and .git, the
// installed-packages and the submodule refusals each left out (their rows red).
func TestAReadAboveTheConfigIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		glob, why string
		change    func(*aboveConfig)
	}{
		{glob: ".gragas/lock.json", why: "a folder of gragas or of git"},
		{glob: "packages/b/.gragas/presets/tsc/tsconfig.json", why: "a folder of gragas or of git"},
		{glob: "pkg/g/.git/c.json", why: "a folder of gragas or of git"},
		// not tracked, as installed packages hardly ever are: "add it to git"
		// would be no way out
		{glob: "node_modules/x/x.json", why: "installed packages"},
		{glob: "node_modules/z/z.json", why: "installed packages"},
		{glob: "packages/b/.gragas/untracked.json", why: "a folder of gragas or of git"},
		// a built file of this project is the project's to add
		{glob: ".gragas/presets/tsc/untracked.json", why: "not tracked"},
		{glob: "pkg/b/untracked.json", why: "not tracked"},
		{glob: "pkg/b/linked.json", why: "a link"},
		{glob: "pkg/b/base.txt", why: "extension"},
		{glob: "pkg/s/c.json", why: "a submodule or a repository of its own"},
		{glob: "pkg/b/TSConfig.json", why: "differs by case"},
		{glob: "untracked.json", why: "not tracked"},
		{glob: "linked.json", why: "a link"},
		{glob: "second.json", why: "could not be read"},
		{glob: "case.json", why: "differs by case"},
		{glob: ".env", why: "extension"},
		// beside it stands tsconfig.base.json, which is not taken for it
		{glob: "tsconfig.base", why: "extension"},
		{glob: "base.js", why: "isolated", change: func(a *aboveConfig) { a.isolated = true }},
		{glob: "tsconfig.base.json", why: "extension", change: func(a *aboveConfig) { a.exts = []string{""} }},
		{glob: ".gragas/presets/tsc/strict.json", why: "changed since"},
		{glob: aboveOwn, why: "not in the lock"},
		{glob: ".gragas/presets/eslint/e.json", why: "another tool"},
		{glob: ".gragas/presets/tsc/x.js", why: "isolated", change: func(a *aboveConfig) { a.isolated = true }},
	} {
		_, tree, err := aboveRead(t, c.glob, false, c.change)
		if !errors.Is(err, port.ErrRefused) || !strings.Contains(err.Error(), c.why) || !strings.Contains(err.Error(), c.glob) {
			t.Errorf("%s: read = %v, want a refusal that says %q", c.glob, err, c.why)
		}
		for _, p := range []string{c.glob, c.glob + ".json"} {
			if _, err := tree.Read(model.Root("/scratch"), p); err == nil {
				t.Errorf("%s: %s is in the scratch folder", c.glob, p)
			}
		}
	}
}

// TestAFileAskedByNameAloneIsRefusedAsItsContentsAre: a read of names takes the
// same judgement.
func TestAFileAskedByNameAloneIsRefusedAsItsContentsAre(t *testing.T) {
	t.Parallel()
	if _, _, err := aboveRead(t, "pkg/b/base.txt", true, nil); !errors.Is(err, port.ErrRefused) {
		t.Errorf("names = %v, want a refusal", err)
	}
}

// TestAWildcardStaysInTheConfigsFolder: in a scratch folder of the project's
// shape a wildcard, of contents or of names alone, gives the config's own
// folder only, at the project's paths.
// Planted: the match left unbounded (both lines red).
func TestAWildcardStaysInTheConfigsFolder(t *testing.T) {
	t.Parallel()
	_, tree, err := aboveRead(t, "**/*.json", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, there := range map[string]bool{"pkg/a/near.json": true, "pkg/a/tsconfig.json": true,
		"tsconfig.base.json": false, "pkg/b/tsconfig.json": false} {
		if _, err := tree.Read(model.Root("/scratch"), name); (err == nil) != there {
			t.Errorf("%s in the scratch folder = %v, want %v", name, err == nil, there)
		}
	}
	res, _, err := aboveRead(t, "**/*.json", true, nil)
	if want := []string{"pkg/a/near.json", "pkg/a/tsconfig.json"}; err != nil || !slices.Equal(res.Paths, want) {
		t.Errorf("names = %q, %v, want %q", res.Paths, err, want)
	}
}
