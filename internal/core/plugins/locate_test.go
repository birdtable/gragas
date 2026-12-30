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

// npmBuild is a package and the version of its installed build.
type npmBuild struct{ Name, Version string }

// locateNpm is the installed build of release in project, by the three steps a
// command takes: the package's name, its folder, and the version there.
func locateNpm(tree port.Tree, release, project model.Root) (npmBuild, error) {
	name, err := plugins.PackageName(tree, release, npmLocate())
	if err != nil {
		return npmBuild{}, err
	}
	dir, err := plugins.OpenBuild(tree, project, "node_modules", name)
	if err != nil {
		return npmBuild{}, err
	}
	version, err := plugins.BuildVersion(tree, dir, name, npmLocate())
	if err != nil {
		return npmBuild{}, err
	}
	return npmBuild{Name: name, Version: version}, nil
}

// TestLocateNpmReadsTheInstalledVersion: the name comes from the release's
// manifest, the version from the build's own manifest below resolve_from.
func TestLocateNpmReadsTheInstalledVersion(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	release := w.Seed("/rel", map[string]string{"package.json": `{"name": "@acme/lint-config"}`})
	project := w.Seed("/proj", map[string]string{"node_modules/@acme/lint-config/package.json": `{"name": "@acme/lint-config", "version": "4.2.0-rc.1"}`})
	got, err := locateNpm(w.Ports().Tree, release, project)
	if err != nil || got.Name != "@acme/lint-config" || got.Version != "4.2.0-rc.1" {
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
	got, err := locateNpm(w.Ports().Tree, release, project)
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
	got, err := locateNpm(w.Ports().Tree, release, project)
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
			got, err := locateNpm(w.Ports().Tree, w.Seed("/rel", rel), w.Seed("/proj", proj))
			if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), c.said) || got != (npmBuild{}) {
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
		got, err := locateNpm(w.Ports().Tree, release, project)
		if n <= 214 {
			if err != nil || got.Version != version {
				t.Errorf("%d bytes: located = %+v, %v; want the version read", n, got, err)
			}
			continue
		}
		if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "over 214 bytes") || got != (npmBuild{}) {
			t.Errorf("%d bytes: located = %+v, %v; want refused as over 214 bytes", n, got, err)
		}
	}
}

// TestLocateHoldsAManifestAtItsBound: a build manifest of one byte under the
// bound and of the bound itself are read, and one byte over is refused as over
// its bound, before anything of it is parsed.
//
// boundary: maxLocatedManifest (1 MiB less a byte and 1 MiB are read, a byte more is refused)
func TestLocateHoldsAManifestAtItsBound(t *testing.T) {
	t.Parallel()
	manifest := func(n int) string {
		const head, tail = `{"version": "1.0.0", "pad": "`, `"}`
		return head + strings.Repeat("x", n-len(head)-len(tail)) + tail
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
		got, err := locateNpm(w.Ports().Tree, release, project)
		if c.read && (err != nil || got.Version != "1.0.0") {
			t.Errorf("%s: located = %+v, %v; want 1.0.0 read", c.name, got, err)
		}
		if !c.read && (!errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "over") || got != (npmBuild{})) {
			t.Errorf("%s: located = %+v, %v; want refused as over its bound", c.name, got, err)
		}
	}
}
