package coreapi

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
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
	man := `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries", "build"], "build": {"requires": [], "names": ["standin.yml"], "inputs": [], "mark": false}, ` +
		`"delivery": "place", "extends": true, "resolve_from": "node_modules", "config_loads_code": false, "place": ["standin.yml"], "setting": {"file": "standin.yml", "at": "/ruleDirs", "form": "list"}, ` +
		`"locate": {"manifest": "package.json", "name": "/name", "version": "/version"}, "warning": false, ` +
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
			lines, err := settingLines("standin", out.settings["standin"], nil, plainWords, wired{}, out.packaged)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(lines, func(l model.WiringLine) bool { return l.Text == want }) {
				t.Errorf("the setting names %v, want %s", lines, want)
			}
		})
	}
}

// TestAFileKeptForAToolReadFromItsPackageIsSaidUnread: no build runs for such
// a tool, so init and check say the file themselves. Risk: settings left from an
// older release stop counting without a word.
func TestAFileKeptForAToolReadFromItsPackageIsSaidUnread(t *testing.T) {
	t.Parallel()
	const at = ".gragas/presets/standin/project.json"
	w := porttest.NewWorld(t)
	root := w.Seed("/project", map[string]string{at: "{}\n"})
	packaged := map[string]string{"standin": "node_modules/@acme/rules/presets/standin"}

	o := ownSettings{tree: w.Ports().Tree, root: root, say: asIs}
	out, err := o.built(t.Context(), toPlace{packaged: packaged}, projectBooked{})
	if err != nil {
		t.Fatal(err)
	}
	want := at + " is not read: the plugin of standin " + readsNoOwn
	if !slices.Equal(out.notes, []string{want}) {
		t.Errorf("init says %q, want %q", out.notes, want)
	}

	c := placedCheck{from: toPlace{packaged: packaged}, l: project.Loaded{Records: project.Records{Lock: &model.LockRecord{}}}}
	if got := c.beside(at); got != "the plugin of standin "+readsNoOwn {
		t.Errorf("check says %q", got)
	}
}

// TestAFileInAFolderOfAToolsFolderIsReadFileByFile: a placed file may lie below
// its tool's folder, beside one of the project's. Risk: the folder of gragas's
// own file is said to be unread, and the project's file in it is never named.
func TestAFileInAFolderOfAToolsFolderIsReadFileByFile(t *testing.T) {
	t.Parallel()
	const built, mine = ".gragas/presets/standin/sub/built.conf", ".gragas/presets/standin/sub/mine.conf"
	w := porttest.NewWorld(t)
	root := w.Seed("/project", map[string]string{built: "a\n", mine: "b\n"})
	files := []project.PlaceFile{{Tool: "standin", Name: "sub/built.conf"}}

	o := ownSettings{tree: w.Ports().Tree, root: root, say: asIs}
	to := toPlace{files: files}
	if err := o.noteUnread("standin", nil, nil, &to); err != nil {
		t.Fatal(err)
	}
	if want := mine + " is not read: the plugin of standin " + readsNoOwn; !slices.Equal(to.notes, []string{want}) {
		t.Errorf("init says %q, want %q", to.notes, want)
	}

	repo, err := o.tree.FS(o.root)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := keptBelow(repo, "")
	if err != nil || !slices.Equal(kept, []string{built, mine}) {
		t.Errorf("kept %q, %v; want the two files", kept, err)
	}
	c := placedCheck{from: toPlace{files: files}, l: project.Loaded{Records: project.Records{Lock: &model.LockRecord{}}}}
	if got := c.beside(built); got != "" {
		t.Errorf("check says of the placed file %q", got)
	}
	if got := c.beside(mine); got == "" {
		t.Errorf("check says nothing of %s", mine)
	}
}

// TestCheckTakesAToolsWayFromTheLock: what is installed changes no tool's way
// at check. Risk: a job with no install is told to place files, and an install
// after an upgrade turns the placed files red.
func TestCheckTakesAToolsWayFromTheLock(t *testing.T) {
	t.Parallel()
	const at = "plugins/standin/1.0.0/"
	const inPackage = "node_modules/@acme/rules/presets/standin"
	const placedAt = ".gragas/presets/standin/standin.yml"
	mod := "\x00asm\x01\x00\x00\x00"
	man := `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], ` +
		`"delivery": "place", "extends": true, "resolve_from": "node_modules", "config_loads_code": false, "place": ["standin.yml"], "setting": {"file": "standin.yml", "at": "/ruleDirs", "form": "list"}, ` +
		`"locate": {"manifest": "package.json", "name": "/name", "version": "/version"}, "warning": false, ` +
		`"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
	released := map[string]string{
		at + pluginbundle.ManifestFile: man, at + "plugin.wasm": mod,
		"presets/standin/standin.yml": "rules\n", "package.json": `{"name": "@acme/rules", "version": "1.0.0"}`,
	}
	locked := []model.LockFile{{Path: placedAt, Digest: digest.Prefixed([]byte("rules\n"))}}
	for name, c := range map[string]struct {
		noName        bool
		installed     string
		lock          []model.LockFile
		packaged      bool
		absent, found int
	}{
		"no install, the lock holds no placed file":   {false, "", nil, true, 1, 0},
		"installed after an upgrade placed the files": {false, "rules\n", locked, false, 0, 0},
		"a changed file in the package":               {false, "other\n", nil, true, 0, 1},
		"a release whose package has no name is said": {true, "", nil, false, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := maps.Clone(released)
			if c.noName {
				files["package.json"] = `{"version": "1.0.0"}`
			}
			got := release.Fetched{Root: w.Seed("/releases/1.0.0", files)}
			for path, data := range files {
				got.List.Files = append(got.List.Files, release.Entry{Path: path, Digest: digest.Hex([]byte(data))})
			}
			project := map[string]string{"go.mod": "module m\n"}
			if c.installed != "" {
				project[inPackage+"/standin.yml"] = c.installed
			}
			root := w.Seed("/project", project)
			out, err := placesOf(w.Ports().Tree, pinnedRelease{held: got}, nil, placedProject{root: root, byLock: true, lock: c.lock})
			if err != nil {
				t.Fatal(err)
			}
			if _, packaged := out.packaged["standin"]; packaged != c.packaged || len(out.files) == 1 == c.packaged {
				t.Errorf("packaged %v placing %v, want packaged %v", packaged, out.files, c.packaged)
			}
			if len(out.absent) != c.absent {
				t.Errorf("not installed: %q, want %d lines", out.absent, c.absent)
			}
			// the package's files are held to the lock as every installed file is
			held := heldInstalled(w.Ports().Tree, root, "", []model.LockFile{{Path: inPackage + "/standin.yml", Digest: digest.Prefixed([]byte("rules\n"))}}, theLock)
			if c.packaged && c.installed != "" && len(held) != c.found {
				t.Errorf("found %v, want %d", held, c.found)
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
