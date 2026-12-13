package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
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

// goLocate() is a Go tool's locate as a plugin of a Go linter states it.
func goLocate() plugin.LocateGoTool {
	return plugin.LocateGoTool{Modfile: "tools/go.mod", Module: "example.com/lint/v2"}
}

const toolsMod = "module example.com/proj/tools\n\ngo 1.25\n\nrequire (\n\texample.com/lint/v2 v2.3.1\n\texample.com/other v1.0.0 // indirect\n)\n"

const toolsSum = "example.com/lint/v2 v2.3.1 h1:AAAAbbbbCCCC=\nexample.com/lint/v2 v2.3.1/go.mod h1:ZZZZ=\n"

// TestLocateGoToolReadsTheRequireAndTheSum: the version is the require
// line's, the hash the go.sum line's for the module itself, not its go.mod.
func TestLocateGoToolReadsTheRequireAndTheSum(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	project := w.Seed("/proj", map[string]string{"tools/go.mod": toolsMod, "tools/go.sum": toolsSum})
	got, err := plugins.LocateGoTool(w.Ports().Tree, project, goLocate())
	if err != nil || got.Name != "example.com/lint/v2" || got.Version != "v2.3.1" || got.Hash != "h1:AAAAbbbbCCCC=" {
		t.Errorf("located = %+v, %v; want example.com/lint/v2 v2.3.1 h1:AAAAbbbbCCCC=", got, err)
	}
}

// TestLocateGoToolRefuses: a modfile that does not say the version, or says
// it of a replaced module, or a go.sum without the hash, is refused, naming
// what; so is a modfile reached through a link.
func TestLocateGoToolRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, mod, sum, said string
	}{
		{"no modfile", "", toolsSum, "the modfile at"},
		{"a modfile go does not read", "module x\nfrobnicate y\n", toolsSum, "not one go reads"},
		{"no require of the module", "module x\n\nrequire example.com/other v1.0.0\n", toolsSum, "requires no version of"},
		{"a replace of the module", toolsMod + "\nreplace example.com/lint/v2 => ../lint\n", toolsSum, "replaces"},
		{"no go.sum", toolsMod, "", "the go.sum at"},
		{"only the go.mod hash", toolsMod, "example.com/lint/v2 v2.3.1/go.mod h1:ZZZZ=\n", "holds no hash of"},
		{"a hash of another version", toolsMod, "example.com/lint/v2 v2.3.0 h1:AAAA=\n", "holds no hash of"},
		{"a modfile over its bound", toolsMod + strings.Repeat("// pad\n", 8<<20/7+1), toolsSum, "over its bound"},
		{"a go.sum over its bound", toolsMod, toolsSum + strings.Repeat("x", 8<<20), "over its bound"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := map[string]string{"tools/keep": ""}
			if c.mod != "" {
				files["tools/go.mod"] = c.mod
			}
			if c.sum != "" {
				files["tools/go.sum"] = c.sum
			}
			got, err := plugins.LocateGoTool(w.Ports().Tree, w.Seed("/proj", files), goLocate())
			if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), c.said) || got != (plugins.Located{}) {
				t.Errorf("located = %+v, %v; want refused saying %q", got, err, c.said)
			}
		})
	}
	t.Run("a modfile through a link", func(t *testing.T) {
		t.Parallel()
		w := porttest.NewWorld(t)
		project := w.Seed("/proj", map[string]string{"real/go.mod": toolsMod, "real/go.sum": toolsSum})
		w.Link(project, "tools", "real")
		if got, err := plugins.LocateGoTool(w.Ports().Tree, project, goLocate()); !errors.Is(err, plugins.ErrNotLocated) || got != (plugins.Located{}) {
			t.Errorf("located = %+v, %v; want a linked modfile refused", got, err)
		}
	})
}
