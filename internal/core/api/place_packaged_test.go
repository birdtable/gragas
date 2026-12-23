package coreapi

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestRulesAreReadFromThePackageWhereItIsInstalled: a tool that extends an
// installed build and places files too has nothing placed where the release's
// package holds its files as released, and has them placed everywhere else,
// each with a line that says which. Risk: the same rules twice, or a project
// with no package, an old one or settings of its own left without them.
func TestRulesAreReadFromThePackageWhereItIsInstalled(t *testing.T) {
	t.Parallel()
	const at = "plugins/standin/1.0.0/"
	const inPackage = "node_modules/@acme/rules/presets/standin"
	mod := "\x00asm\x01\x00\x00\x00"
	man := `{"contract": 3, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries", "merge"], ` +
		`"delivery": "place", "extends": true, "resolve_from": "node_modules", "config_loads_code": false, "place": ["standin.yml"], "setting": {"file": "standin.yml", "at": "/ruleDirs", "form": "list"}, ` +
		`"merge": {"project": "project.json", "file": "standin.yml"}, "locate": {"manifest": "package.json", "name": "/name", "version": "/version"}, "warning": false, ` +
		`"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
	released := map[string]string{
		at + pluginbundle.ManifestFile: man, at + "plugin.wasm": mod,
		"presets/standin/standin.yml": "rules\n", "package.json": `{"name": "@acme/rules", "version": "1.0.0"}`,
	}
	for name, c := range map[string]struct {
		project  map[string]string
		packaged bool
		says     string
	}{
		"the package is installed":       {map[string]string{inPackage + "/standin.yml": "rules\n"}, true, "are read from " + inPackage},
		"there is no package":            {nil, false, "does not hold standin.yml"},
		"the package holds another file": {map[string]string{inPackage + "/standin.yml": "other\n"}, false, "is not the release's file"},
		"the project has its own settings": {map[string]string{
			inPackage + "/standin.yml": "rules\n", ".gragas/presets/standin/project.json": "{}",
		}, false, "keeps its own project.json"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			got := release.Fetched{Root: w.Seed("/releases/1.0.0", released)}
			for path, data := range released {
				got.List.Files = append(got.List.Files, release.Entry{Path: path, Digest: digest.Hex([]byte(data))})
			}
			project := map[string]string{"go.mod": "module m\n"}
			maps.Copy(project, c.project)
			out, err := placesOf(w.Ports().Tree, pinnedRelease{held: got}, nil, placedProject{root: w.Seed("/project", project)})
			if err != nil {
				t.Fatal(err)
			}
			assertMoved(t, out, c.packaged)
			if placed := len(out.files) == 1; placed == c.packaged {
				t.Errorf("placed %v, want the package's %v", out.files, c.packaged)
			}
			if len(out.notes) != 1 || !strings.Contains(out.notes[0], c.says) {
				t.Errorf("said %q, want one line with %q", out.notes, c.says)
			}
			want := ".gragas/presets/standin/standin.yml"
			if c.packaged {
				want = inPackage + "/standin.yml"
			}
			lines, err := settingLines("standin", out.settings["standin"], plainWords, out.packaged)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(lines, func(l model.WiringLine) bool { return l.Text == want }) {
				t.Errorf("the setting names %v, want %s", lines, want)
			}
		})
	}
}

// assertMoved holds the move between the two ways to leaving nothing behind: a
// project that had the file placed loses it where the package is read, and one
// that read the package gets the file, with nothing else to take away.
func assertMoved(t *testing.T, out toPlace, packaged bool) {
	t.Helper()
	const at = ".gragas/presets/standin/standin.yml"
	w := porttest.NewWorld(t)
	held, have := []model.LockFile{}, map[string]string{"go.mod": "module m\n"}
	if packaged {
		held, have[at] = []model.LockFile{{Path: at, Digest: digest.Prefixed([]byte("rules\n"))}}, "rules\n"
	}
	placed, _, err := placing(w.Ports().Tree, w.Seed("/moved", have), "", out, held, placeWords{"gragas upgrade", asIs})
	if err != nil {
		t.Fatal(err)
	}
	if len(placed.Changes) != 1 || !strings.Contains(placed.Changes[0].Entity, "standin.yml") {
		t.Errorf("changes %v, want one at %s", placed.Changes, at)
	}
	if gone := len(placed.Tools) == 0; gone != packaged {
		t.Errorf("the lock holds %v after the move", placed.Tools)
	}
}
