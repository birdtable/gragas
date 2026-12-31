package coreapi_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPluginTestRefusesAToolNamedGragas: the author's own check fails a
// manifest whose tool is gragas and says why. Risk: the author learns it only
// where the plugin is installed.
func TestPluginTestRefusesAToolNamedGragas(t *testing.T) {
	t.Parallel()
	files := pluginBundle()
	files["plugin.json"] = strings.NewReplacer(`"tool": "lint-a"`, `"tool": "gragas"`, `"id": "lint-a"`, `"id": "gragas"`).Replace(files["plugin.json"])
	w := porttest.NewWorld(t)
	w.Seed("plugins/lint-a/2.0.0", files)
	w.PluginsOf().Trial = pluginModule(t, files, nil)
	w.PluginsOf().OnJudge = func(m plugin.Tool) error {
		if err := plugins.Judge(m); err != nil {
			return fmt.Errorf("%w: %w", port.ErrManifest, err)
		}
		return nil
	}
	got, err := coreapi.PluginTest(t.Context(), w.Ports(), "plugins/lint-a/2.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(got.Checks, func(c model.PluginCheck) bool { return c.N == model.PluginOpenerCheck })
	if i < 0 || got.Checks[i].Status != model.CheckFailed || !strings.Contains(strings.Join(got.Checks[i].What, "\n"), "gragas's own name") {
		t.Errorf("C25 %+v, want it failed, saying the name is gragas's own", got.Checks)
	}
}

// TestShowPluginRefusesAToolNamedGragas: a manifest whose tool is gragas is
// refused before any screen of grants is built for a yes. Hosted only: it
// reads what an approval covers. Risk: a person approves a plugin that no run
// opens.
func TestShowPluginRefusesAToolNamedGragas(t *testing.T) {
	t.Parallel()
	w, b := approveWorld(t)
	manifest := strings.NewReplacer(`"tool": "standin"`, `"tool": "gragas"`, `"id": "standin"`, `"id": "gragas"`).Replace(string(listManifest("own", "1.0.0")))
	b.Put("r", model.PluginRef{Name: "own", Version: "1.0.0"}, []byte(manifest), listWasm())
	got, err := coreapi.ShowPlugin(t.Context(), b, w.Ports().Trust, nil, "r", "own")
	if !errors.Is(err, port.ErrManifest) || !strings.Contains(err.Error(), "gragas's own name") || !strings.Contains(err.Error(), "the plugin own 1.0.0") || len(got.Grants) != 0 {
		t.Errorf("ShowPlugin = %+v, %v; want ErrManifest and no grants", got, err)
	}
}
