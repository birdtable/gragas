package coreapi_test

import (
	"context"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestEveryDeclaredPresetFileIsWrittenAndAShortAnswerWritesNothing: a plugin
// that declares a second file has both written, and an answer short of one
// writes neither.
// Risk: a config that extends a file that was never written.
func TestEveryDeclaredPresetFileIsWrittenAndAShortAnswerWritesNothing(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, answered []plugin.PresetFile) (map[string]bool, error) {
		t.Helper()
		w, root := presetBook(t, twoRulesOneKey("error"), nil)
		p := porttest.NewStandinPlugin()
		p.Facts.Tool = "lint-a"
		p.Facts.Needs = []string{plugin.FeaturePresetFiles}
		p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf", Mark: true, More: []plugin.PresetExtra{{Path: "more/library.conf"}}}
		p.OnPreset = func(plugin.PresetRequest) (plugin.PresetResponse, error) {
			return plugin.PresetResponse{Files: answered}, nil
		}
		w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
		c, _, err := coreapi.Preset(context.Background(), w.Ports(), changeAsk(root, "gragas preset"))
		if err == nil {
			c.Apply(context.Background(), "")
		}
		written := map[string]bool{}
		for _, f := range []string{"standin.conf", "more/library.conf"} {
			if _, rerr := w.Ports().Tree.Read(root, "presets/lint-a/"+f); rerr == nil {
				written[f] = true
			}
		}
		return written, err
	}
	both := []plugin.PresetFile{{Path: "more/library.conf", Text: "y\n"}, {Path: "standin.conf", Text: "x\n"}}
	got, err := run(t, both)
	if err != nil || len(got) != 2 {
		t.Errorf("a whole answer: written %v, err %v; want both files", got, err)
	}
	got, err = run(t, both[1:])
	if err == nil || len(got) != 0 {
		t.Errorf("a short answer: written %v, err %v; want a refusal and no file", got, err)
	}
}
