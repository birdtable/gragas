package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// npmLocate() is a package locate as a plugin of a linter states it.
func npmLocate() plugin.LocateNpm {
	return plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}
}

// TestLocateNpmReadsTheInstalledVersion: the name comes from the release's
// manifest, the version from the build's own manifest below resolve_from.
func TestLocateNpmReadsTheInstalledVersion(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	release := w.Seed("/rel", map[string]string{"package.json": `{"name": "@acme/lint-config"}`})
	project := w.Seed("/proj", map[string]string{"node_modules/@acme/lint-config/package.json": `{"name": "@acme/lint-config", "version": "4.2.0-rc.1"}`})
	got, err := plugins.LocateNpm(w.Ports().Tree, release, project, "node_modules", npmLocate())
	if err != nil || got.Name != "@acme/lint-config" || got.Version != "4.2.0-rc.1" || got.Hash != "" {
		t.Errorf("located = %+v, %v; want @acme/lint-config at 4.2.0-rc.1", got, err)
	}
}

// TestLocateNpmFollowsALinkThatStaysInside: a store-linked layout, where
// node_modules/<name> is a link into node_modules/.pnpm, is read.
func TestLocateNpmFollowsALinkThatStaysInside(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	release := w.Seed("/rel", map[string]string{"package.json": `{"name": "lintcfg"}`})
	project := w.Seed("/proj", map[string]string{"node_modules/.pnpm/lintcfg@3.1.0/node_modules/lintcfg/package.json": `{"version": "3.1.0"}`})
	w.Link(project, "node_modules/lintcfg", ".pnpm/lintcfg@3.1.0/node_modules/lintcfg")
	got, err := plugins.LocateNpm(w.Ports().Tree, release, project, "node_modules", npmLocate())
	if err != nil || got.Version != "3.1.0" {
		t.Errorf("located = %+v, %v; want 3.1.0 through the link", got, err)
	}
}

// TestLocateNpmRefusesALinkThatLeadsOut: a link from node_modules/<name> to
// a folder outside the project is refused as outside, and nothing there is
// read.
func TestLocateNpmRefusesALinkThatLeadsOut(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	release := w.Seed("/rel", map[string]string{"package.json": `{"name": "lintcfg"}`})
	project := w.Seed("/proj", map[string]string{"node_modules/keep": ""})
	w.Seed("/elsewhere", map[string]string{"lintcfg/package.json": `{"version": "9.9.9"}`})
	w.Link(project, "node_modules/lintcfg", "../../elsewhere/lintcfg")
	got, err := plugins.LocateNpm(w.Ports().Tree, release, project, "node_modules", npmLocate())
	if !errors.Is(err, port.ErrOutside) || !errors.Is(err, plugins.ErrNotLocated) || got.Version != "" {
		t.Errorf("located = %+v, %v; want the link refused as outside", got, err)
	}
}

// TestLocateNpmRefuses: each way the files fail to say where the build is
// and which version it is is refused, naming what.
func TestLocateNpmRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, release, build, said string
	}{
		{"no release manifest", "", `{"version": "1.0.0"}`, "the release's manifest"},
		{"a release manifest that is not a document", `{"name": `, `{"version": "1.0.0"}`, "not a document"},
		{"no name at the pointer", `{"nom": "x"}`, `{"version": "1.0.0"}`, "holds no word at"},
		{"a name that is not a string", `{"name": 3}`, `{"version": "1.0.0"}`, "holds no word at"},
		{"a name that climbs", `{"name": "../../secrets"}`, `{"version": "1.0.0"}`, "not a package's name"},
		{"a name with a second folder", `{"name": "@a/b/c"}`, `{"version": "1.0.0"}`, "not a package's name"},
		{"a name of a dot", `{"name": "."}`, `{"version": "1.0.0"}`, "not a package's name"},
		{"no build", `{"name": "lintcfg"}`, "", "the folder of"},
		{"no version", `{"name": "lintcfg"}`, `{}`, "holds no word at"},
		{"a version with a control", `{"name": "lintcfg"}`, `{"version": "1.0.0\u001b[2J"}`, "not a version"},
		{"a version over the bound", `{"name": "lintcfg"}`, `{"version": "` + strings.Repeat("1", 215) + `"}`, "over 214 bytes"},
		{"a build manifest over its bound", `{"name": "lintcfg"}`, `{"version": "1.0.0", "pad": "` + strings.Repeat("x", 1<<20) + `"}`, "over its bound"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			rel := map[string]string{"keep": ""}
			if c.release != "" {
				rel["package.json"] = c.release
			}
			proj := map[string]string{"node_modules/keep": ""}
			if c.build != "" {
				proj["node_modules/lintcfg/package.json"] = c.build
			}
			got, err := plugins.LocateNpm(w.Ports().Tree, w.Seed("/rel", rel), w.Seed("/proj", proj), "node_modules", npmLocate())
			if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), c.said) || got != (plugins.Located{}) {
				t.Errorf("located = %+v, %v; want refused saying %q", got, err, c.said)
			}
		})
	}
}

// TestLocateNpmHoldsAWordAtItsBound: a version of 213 and of 214 bytes is
// read, and one of 215 is refused as over the bound.
//
// boundary: maxLocatedWord (213 and 214 bytes are read, 215 are refused)
func TestLocateNpmHoldsAWordAtItsBound(t *testing.T) {
	t.Parallel()
	for _, n := range []int{213, 214, 215} {
		w := porttest.NewWorld(t)
		version := strings.Repeat("1", n)
		release := w.Seed("/rel", map[string]string{"package.json": `{"name": "lintcfg"}`})
		project := w.Seed("/proj", map[string]string{"node_modules/lintcfg/package.json": `{"version": "` + version + `"}`})
		got, err := plugins.LocateNpm(w.Ports().Tree, release, project, "node_modules", npmLocate())
		if n <= 214 {
			if err != nil || got.Version != version {
				t.Errorf("%d bytes: located = %+v, %v; want the version read", n, got, err)
			}
			continue
		}
		if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "over 214 bytes") || got != (plugins.Located{}) {
			t.Errorf("%d bytes: located = %+v, %v; want refused as over 214 bytes", n, got, err)
		}
	}
}

// TestLocateHoldsEachFileReadAtItsBound: a build manifest and a go.sum of
// one byte under their bound and of the bound itself are read, and one byte
// over is refused as over its bound, before anything of it is parsed; the
// modfile's own bound is held by the adapter that reads it.
//
// boundary: maxLocatedManifest (1 MiB less a byte and 1 MiB are read, a byte more is refused)
// boundary: maxLocatedGoFile (8 MiB less a byte and 8 MiB are read, a byte more is refused)
func TestLocateHoldsEachFileReadAtItsBound(t *testing.T) {
	t.Parallel()
	manifest := func(n int) string {
		const head, tail = `{"version": "1.0.0", "pad": "`, `"}`
		return head + strings.Repeat("x", n-len(head)-len(tail)) + tail
	}
	gosum := func(n int) string {
		return toolsSum + strings.Repeat("x", n-len(toolsSum)-len("\n")) + "\n"
	}
	for _, c := range []struct {
		name string
		n    int
		read bool
	}{
		{"a manifest of 1 MiB less a byte", 1<<20 - 1, true},
		{"a manifest of 1 MiB", 1 << 20, true},
		{"a manifest of 1 MiB and a byte", 1<<20 + 1, false},
	} {
		w := porttest.NewWorld(t)
		release := w.Seed("/rel", map[string]string{"package.json": `{"name": "lintcfg"}`})
		project := w.Seed("/proj", map[string]string{"node_modules/lintcfg/package.json": manifest(c.n)})
		got, err := plugins.LocateNpm(w.Ports().Tree, release, project, "node_modules", npmLocate())
		if c.read && (err != nil || got.Version != "1.0.0") {
			t.Errorf("%s: located = %+v, %v; want 1.0.0 read", c.name, got, err)
		}
		if !c.read && (!errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "over") || got != (plugins.Located{})) {
			t.Errorf("%s: located = %+v, %v; want refused as over its bound", c.name, got, err)
		}
	}
	for _, c := range []struct {
		name string
		n    int
		read bool
	}{
		{"a go.sum of 8 MiB less a byte", 8<<20 - 1, true},
		{"a go.sum of 8 MiB", 8 << 20, true},
		{"a go.sum of 8 MiB and a byte", 8<<20 + 1, false},
	} {
		w := porttest.NewWorld(t)
		project := w.Seed("/proj", map[string]string{"tools/go.sum": gosum(c.n)})
		w.SeedDependencies(project, "tools/go.mod", toolsRows())
		got, err := locateGo(w, project)
		if c.read && (err != nil || got.Version != "v2.3.1") {
			t.Errorf("%s: located = %+v, %v; want v2.3.1 read", c.name, got, err)
		}
		if !c.read && (!errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "over") || got != (plugins.Located{})) {
			t.Errorf("%s: located = %+v, %v; want refused as over its bound", c.name, got, err)
		}
	}
}

// goLocate() is a Go tool's locate as a plugin of a Go linter states it.
func goLocate() plugin.LocateGoTool {
	return plugin.LocateGoTool{Modfile: "tools/go.mod", Module: "example.com/lint/v2"}
}

// toolsRows are the rows of toolsMod as the Dependencies port gives them.
func toolsRows() []model.Dependency {
	return []model.Dependency{
		{Name: "example.com/lint/v2", Version: "v2.3.1", Ecosystem: model.EcosystemGo},
		{Name: "example.com/other", Version: "v1.0.0", Ecosystem: model.EcosystemGo},
	}
}

// locateGo is LocateGoTool over w's Tree and Dependencies.
func locateGo(w *porttest.World, project model.Root) (plugins.Located, error) {
	p := w.Ports()
	return plugins.LocateGoTool(p.Tree, p.Dependencies, project, goLocate())
}

const toolsSum = "example.com/lint/v2 v2.3.1 h1:AAAAbbbbCCCC=\nexample.com/lint/v2 v2.3.1/go.mod h1:ZZZZ=\n"

// TestLocateGoToolReadsTheRequireAndTheSum: the version is the require
// line's, as the port's row gives it, the hash the go.sum line's for the
// module itself, not its go.mod.
func TestLocateGoToolReadsTheRequireAndTheSum(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	project := w.Seed("/proj", map[string]string{"tools/go.sum": toolsSum})
	// a row of another ecosystem under the same name is not the module's
	other := append(toolsRows(), model.Dependency{Name: "example.com/lint/v2", Version: "v9.9.9", Ecosystem: model.EcosystemNode})
	w.SeedDependencies(project, "tools/go.mod", other)
	got, err := locateGo(w, project)
	if err != nil || got.Name != "example.com/lint/v2" || got.Version != "v2.3.1" || got.Hash != "h1:AAAAbbbbCCCC=" {
		t.Errorf("located = %+v, %v; want example.com/lint/v2 v2.3.1 h1:AAAAbbbbCCCC=", got, err)
	}
}

// TestLocateGoToolRefusesAModfileNotNamedGoMod: the adapter reads a go.mod and
// no other name, so a modfile of another name is refused by that, not as one
// that requires nothing.
func TestLocateGoToolRefusesAModfileNotNamedGoMod(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	project := w.Seed("/proj", map[string]string{"tools/tools.sum": toolsSum})
	w.SeedDependencies(project, "tools/tools.mod", toolsRows())
	l := goLocate()
	l.Modfile = "tools/tools.mod"
	p := w.Ports()
	got, err := plugins.LocateGoTool(p.Tree, p.Dependencies, project, l)
	if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "not named go.mod") || got != (plugins.Located{}) {
		t.Errorf("located = %+v, %v; want refused saying not named go.mod", got, err)
	}
}

// TestLocateGoToolRefuses: a modfile that does not say the version, or says
// it of a replaced module, or that the port cannot read, or a go.sum without
// the hash, is refused, naming what.
func TestLocateGoToolRefuses(t *testing.T) {
	t.Parallel()
	replaced := toolsRows()
	replaced[0].Replaced = true
	for _, c := range []struct {
		name string
		rows []model.Dependency
		err  error
		sum  string
		said string
	}{
		{"a modfile the port cannot read", nil, errors.New("tools/go.mod: not a go.mod"), toolsSum, "not a go.mod"},
		{"no modfile", nil, nil, toolsSum, "requires no version of"},
		{"no require of the module", toolsRows()[1:], nil, toolsSum, "requires no version of"},
		{"a replace of the module", replaced, nil, toolsSum, "replaces"},
		{"no go.sum", toolsRows(), nil, "", "the go.sum at"},
		{"only the go.mod hash", toolsRows(), nil, "example.com/lint/v2 v2.3.1/go.mod h1:ZZZZ=\n", "holds no hash of"},
		{"a hash of another version", toolsRows(), nil, "example.com/lint/v2 v2.3.0 h1:AAAA=\n", "holds no hash of"},
		{"a go.sum over its bound", toolsRows(), nil, toolsSum + strings.Repeat("x", 8<<20), "over its bound"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := map[string]string{"tools/keep": ""}
			if c.sum != "" {
				files["tools/go.sum"] = c.sum
			}
			project := w.Seed("/proj", files)
			if c.err != nil {
				w.SeedDependenciesRefused(project, "tools/go.mod", c.err)
			} else {
				w.SeedDependencies(project, "tools/go.mod", c.rows)
			}
			got, err := locateGo(w, project)
			if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), c.said) || got != (plugins.Located{}) {
				t.Errorf("located = %+v, %v; want refused saying %q", got, err, c.said)
			}
		})
	}
}
