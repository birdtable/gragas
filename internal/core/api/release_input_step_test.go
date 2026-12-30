package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAChangedPresetInputIsAMinorOfTheRelease: a release that differs from the
// last only in an input's bytes is a minor, and its changelog names the input.
//
// Risk: a shared setting can't be released, or changes without a word. Planted:
// the rules, the presets and the plugins alone compared.
func TestAChangedPresetInputIsAMinorOfTheRelease(t *testing.T) {
	t.Parallel()
	const at = "presets/golangci-lint/"
	w, ask := inputWorld(t, map[string]string{at + "settings.yml": "linters: {}\n"})
	first := plannedOf(t, w, ask)
	last := map[string]string{}
	for _, f := range first.Files {
		last[f.Path] = string(f.Data)
	}
	if _, held := last[at+"settings.yml"]; !held {
		t.Fatalf("control: the release ships no input: %v", maps.Keys(last))
	}
	changed := maps.Clone(last)
	changed[at+"settings.yml"] = "linters: {enable: [errcheck]}\n"
	added := maps.Clone(last)
	delete(added, at+"settings.yml")
	removed := maps.Clone(last)
	removed[at+"old.yml"] = "x\n"
	for name, c := range map[string]struct {
		previous    map[string]string
		level, line string
	}{
		"the same": {last, "", ""},
		"changed":  {changed, "minor", "the preset input " + at + "settings.yml has other contents"},
		"new":      {added, "minor", "the preset input " + at + "settings.yml is new"},
		"removed":  {removed, "minor", "the preset input " + at + "old.yml is no longer shipped"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ask := inputWorld(t, map[string]string{at + "settings.yml": "linters: {}\n"})
			w.Seed("/releases/last", c.previous)
			ask.Previous = "/releases/last"
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if got.Nothing != (c.level == "") || got.Level != c.level {
				t.Fatalf("plan = nothing %v, level %q; want level %q", got.Nothing, got.Level, c.level)
			}
			if note := got.Changelog.Note; !strings.Contains(note, c.line) {
				t.Errorf("note %q; want it to say %q", note, c.line)
			}
		})
	}
}

// TestAnInputAPresetPatternMatchesIsStillAnInput: a manifest's own input counts
// as an input of the last release, though a pattern of build.names matches it.
//
// Risk: the input reads as new in every release, so there is always something to
// release. Planted: the patterns alone tell a preset file from an input.
func TestAnInputAPresetPatternMatchesIsStillAnInput(t *testing.T) {
	t.Parallel()
	const at = "presets/golangci-lint/"
	world := func() (*porttest.World, coreapi.ReleaseAsk) {
		w, ask := ownerWorldOf(t, "package wrap\n", map[string]string{at + "settings.yml": "linters: {}\n"})
		p := porttest.NewStandinPlugin()
		p.Facts.Name, p.Facts.Tool, p.Facts.Extends = "golangci-lint", "golangci-lint", true
		declared := standinBuild(false, "settings.yml")
		declared.Names = append(declared.Names, "*.yml")
		buildsText(p, declared, "a\n")
		ref := model.PluginRef{Name: "golangci-lint", Version: "1.0.0"}
		w.PluginsOf().Install(string(ask.Root), ref, p)
		w.SeedBundles(string(ask.Root), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle, Read: proveBundle}})
		return w, ask
	}
	w, ask := world()
	last := map[string]string{}
	for _, f := range plannedOf(t, w, ask).Files {
		last[f.Path] = string(f.Data)
	}
	w, ask = world()
	w.Seed("/releases/last", last)
	ask.Previous = "/releases/last"
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if !got.Nothing {
		t.Errorf("plan = level %q, note %q; want nothing to release", got.Level, got.Changelog.Note)
	}
}
