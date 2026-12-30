package plugins_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// many are n paths of installed_at, each its own.
func many(n int) []string {
	paths := make([]string, n)
	for i := range paths {
		paths[i] = fmt.Sprintf("v%d/{version}", i)
	}
	return paths
}

// TestJudgeTakesWhereAToolIsInstalled: each layout a package manager writes is
// a path the judge and the manifest's decoder take, up to 16 of them.
func TestJudgeTakesWhereAToolIsInstalled(t *testing.T) {
	t.Parallel()
	for _, paths := range [][]string{
		{".venv/lib/python3.13/site-packages/lintel-{version}.dist-info", ".venv/Lib/site-packages/lintel-{version}.dist-info"},
		{"vendor/bundle/ruby/3.4.0/gems/lintel-{version}"},
		{"tools/{version}/lintel"},
		{"{version}"},
		{"node_modules/.pnpm/eslint@{version}", "node_modules/.pnpm/typescript@{version}", "node_modules/.pnpm/@ast-grep+cli@{version}"},
		{strings.Repeat("a", 247) + "{version}"},
		many(16),
	} {
		m := extending()
		m.InstalledAt, m.Needs = paths, []string{plugin.FeatureInstalledAt}
		if err := plugins.Judge(m); err != nil {
			t.Errorf("%q: Judge = %v, want nothing against it", paths, err)
		}
		var back plugin.Tool
		if err := back.FromCanon(m.ToCanon()); err != nil {
			t.Errorf("%q: the generated types refuse it: %v", paths, err)
		}
	}
}

// TestJudgeRefusesAnInstalledAtThatIsNoPath: a path that could leave the
// project, names no version or more than one, or holds a wildcard of another
// kind is refused at its own pointer, in a manifest built in Go too. The
// schema's refusals are rows of testdata/plugin-v3/manifest.invalid.json.
// Risk: gragas reads names outside the project, or guesses a version.
//
// boundary: maxInstalledAtPath (256 bytes pass, 257 are refused)
func TestJudgeRefusesAnInstalledAtThatIsNoPath(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, path, msg string }{
		{"no version", "vendor/lintel", "0 times"},
		{"two versions", "{version}/lintel-{version}", "2 times"},
		{"another placeholder", "lib/{python}/lintel-{version}", "opens no placeholder"},
		{"a step up", "a/../lintel-{version}", "relative to the project"},
		{"a step up first", "../lintel-{version}", "relative to the project"},
		{"a step that is the folder itself", "./lintel-{version}", "relative to the project"},
		{"two dots before the version", "a/..{version}", "relative to the project"},
		{"an absolute path", "/lintel-{version}", "relative to the project"},
		{"a colon", "lib:a/lintel-{version}", "relative to the project"},
		{"a star", "lib/*/lintel-{version}", "relative to the project"},
		{"a question mark", "lib/lintel-{version}?", "relative to the project"},
		{"an empty step", "lib//lintel-{version}", "relative to the project"},
		{"a slash at the end", "lib/lintel-{version}/", "relative to the project"},
		{"an empty path", "", "0 times"},
		{"a control character", "lib/\x1b[2Jlintel-{version}", "relative to the project"},
		{"past 256 bytes", strings.Repeat("a", 248) + "{version}", "at most 256"},
		{"a .git folder", ".git/lintel-{version}", ".git folder"},
	} {
		m := extending()
		m.InstalledAt, m.Needs = []string{"ok/{version}", c.path}, []string{plugin.FeatureInstalledAt}
		err := plugins.Judge(m)
		if err == nil || !strings.Contains(err.Error(), "/installed_at/1") || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s: %v, want a refusal at /installed_at/1 holding %q", c.name, err, c.msg)
		}
		if err != nil && strings.Contains(err.Error(), "\x1b") {
			t.Errorf("%s: the refusal holds the control character as it is", c.name)
		}
	}
}

// TestJudgeHoldsInstalledAtToItsFeature: the paths and the feature
// installed-at are held together, so an engine that does not know the field
// refuses the plugin; a list is 1 to 16 paths, each given once.
//
// boundary: maxInstalledAt (16 paths pass, 17 are refused)
func TestJudgeHoldsInstalledAtToItsFeature(t *testing.T) {
	t.Parallel()
	feature := []string{plugin.FeatureInstalledAt}
	for _, c := range []struct {
		name         string
		paths, needs []string
		path         string
	}{
		{"both", many(1), feature, ""},
		{"neither", nil, nil, ""},
		{"no feature", many(1), nil, "/installed_at"},
		{"the feature alone", nil, feature, "/needs/0"},
		{"no path", []string{}, feature, "/installed_at"},
		{"16 paths", many(16), feature, ""},
		{"17 paths", many(17), feature, "/installed_at"},
		{"a path twice", append(many(2), many(1)...), feature, "/installed_at/2"},
	} {
		m := extending()
		m.InstalledAt, m.Needs = c.paths, c.needs
		err := plugins.Judge(m)
		if (err == nil) != (c.path == "") || err != nil && !strings.Contains(err.Error(), c.path) {
			t.Errorf("%s: %v, want a refusal at %q", c.name, err, c.path)
		}
	}
}
