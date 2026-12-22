package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// manifestOnly is a served plugin of which only the manifest is asked.
type manifestOnly struct {
	port.Plugin
	facts plugin.Tool
}

func (m manifestOnly) Manifest() plugin.Tool { return m.facts }

// TestProveTellsAToolOfSeveralPresetFilesNoConfigPath: a tool of one file is
// told it, and a tool of several is told none.
// Risk: a tool loads the first of its files alone and a rule of another never
// runs.
func TestProveTellsAToolOfSeveralPresetFilesNoConfigPath(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		more []plugin.PresetExtra
		want string
	}{
		"one file":      {want: "standin.conf"},
		"several files": {more: []plugin.PresetExtra{{Path: "more.conf"}}},
	} {
		served := manifestOnly{facts: plugin.Tool{Preset: &plugin.ManifestPreset{Path: "standin.conf", More: c.more}}}
		book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Bindings: []model.Binding{{Tool: "lint-a"}}}}}
		gen := link.Generated{Files: []link.PresetFile{{Tool: "lint-a", File: model.File{Path: "standin.conf"}}}}
		got, _ := proveTools(book, map[string]port.Plugin{"lint-a": served}, gen, map[string][]string{"lint-a": {"1.0.0"}})
		if len(got) != 1 || got[0].ConfigPath != c.want {
			t.Errorf("%s: proved as %+v, want the config path %q", name, got, c.want)
		}
	}
}
