package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestBuildNameIsThePackageOrTheModuleTheReleaseNames: an extends line's
// {build} is the package name the release's manifest holds at the npm
// locate's pointer, or the Go tool locate's module, and never a path of the
// project. Planted failure: the name read from the project's own files.
func TestBuildNameIsThePackageOrTheModuleTheReleaseNames(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	release := w.Seed("/rel", map[string]string{"package.json": `{"name": "@acme/lint-config"}`})
	l := npmLocate()
	got, err := plugins.BuildName(w.Ports().Tree, release, plugin.Locate{Npm: &l})
	if err != nil || got != "@acme/lint-config" {
		t.Errorf("npm: %q, %v; want @acme/lint-config", got, err)
	}
	g := goLocate()
	got, err = plugins.BuildName(w.Ports().Tree, release, plugin.Locate{GoTool: &g})
	if err != nil || got != "example.com/lint/v2" {
		t.Errorf("go tool: %q, %v; want example.com/lint/v2", got, err)
	}
}

// TestBuildNameRefuses: each answer that names no one build, or a name that
// is not a package's or a module's, is refused as not located, naming why.
// Planted failure: a name that climbs, or a module path go refuses, filled
// into the extends line.
func TestBuildNameRefuses(t *testing.T) {
	t.Parallel()
	n, g := npmLocate(), goLocate()
	bad := plugin.LocateGoTool{Modfile: "go.mod", Module: "../../etc"}
	for _, c := range []struct {
		name, manifest string
		l              plugin.Locate
		said           string
	}{
		{"no form", `{"name": "lintcfg"}`, plugin.Locate{}, "no one form"},
		{"both forms", `{"name": "lintcfg"}`, plugin.Locate{Npm: &n, GoTool: &g}, "no one form"},
		{"a package name that climbs", `{"name": "../../secrets"}`, plugin.Locate{Npm: &n}, "not a package's name"},
		{"a package name with a control", `{"name": "a\u001b[2J"}`, plugin.Locate{Npm: &n}, "not a package's name"},
		{"no name at the pointer", `{"nom": "x"}`, plugin.Locate{Npm: &n}, "holds no word at"},
		{"a module go refuses", `{"name": "lintcfg"}`, plugin.Locate{GoTool: &bad}, "not a module path"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			release := w.Seed("/rel", map[string]string{"package.json": c.manifest})
			got, err := plugins.BuildName(w.Ports().Tree, release, c.l)
			if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), c.said) || got != "" {
				t.Errorf("got %q, %v; want refused saying %q", got, err, c.said)
			}
		})
	}
}
