package coreapi_test

import (
	"context"
	"slices"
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

// severalPresetFiles installs for lint-a a plugin that declares standin.conf
// and then more/library.conf, which sorts before it, and answers both.
func severalPresetFiles(w *porttest.World, root model.Root) {
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Needs = []string{plugin.FeaturePresetFiles}
	p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf", Mark: true, More: []plugin.PresetExtra{{Path: "more/library.conf"}}}
	p.OnPreset = func(plugin.PresetRequest) (plugin.PresetResponse, error) {
		return plugin.PresetResponse{Files: []plugin.PresetFile{{Path: "standin.conf", Text: "x\n"}, {Path: "more/library.conf", Text: "y\n"}}}, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
}

// TestExplainNamesEveryFileOfAToolOfSeveralAndNeverTheFirstAlone: explain
// starts no tool, so it cannot say which file holds a key.
// Risk: a reader opens the first file and finds no such entry.
func TestExplainNamesEveryFileOfAToolOfSeveralAndNeverTheFirstAlone(t *testing.T) {
	t.Parallel()
	w, root := presetBook(t, presetRulesActive(), nil)
	severalPresetFiles(w, root)
	e, err := coreapi.ExplainRule(context.Background(), w.Ports(), root, "go.errors.1", coreapi.ExplainAsk{})
	if err != nil || len(e.Rules) != 1 || len(e.Rules[0].Bindings) != 1 {
		t.Fatalf("explained %+v, %v", e, err)
	}
	if got, want := e.Rules[0].Bindings[0].Preset, "one of standin.conf, more/library.conf"; got != want {
		t.Errorf("the entry ships to %q, want %q", got, want)
	}
}

// TestAReleaseListsATooLsPresetFilesAsTheManifestDeclaresThem: the order is the
// manifest's, not the paths'.
func TestAReleaseListsAToolsPresetFilesAsTheManifestDeclaresThem(t *testing.T) {
	t.Parallel()
	w, root := presetBook(t, presetRulesActive(), nil)
	severalPresetFiles(w, root)
	w.SeedAssets(map[string]string{"release/actions.json": actionsTable(t)})
	b, err := coreapi.AssembleBundle(t.Context(), w.Ports(), coreapi.BundleAsk{
		Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-06"}, Released: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range b.Presets {
		got = append(got, x.Path)
	}
	if want := []string{"presets/lint-a/standin.conf", "presets/lint-a/more/library.conf"}; !slices.Equal(got, want) {
		t.Errorf("the bundle lists %q, want %q", got, want)
	}
}
