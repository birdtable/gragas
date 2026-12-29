package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPluginWithNoPresetAndNoReaderIsNotReleased: a release holds only the
// plugins that write a preset, so a plugin that writes none is released only
// where a row of the readers file reads its tool's config. A count-only row
// and a no-config row read none. Planted: each row taken for a reader.
func TestAPluginWithNoPresetAndNoReaderIsNotReleased(t *testing.T) {
	t.Parallel()
	const tool = "golangci-lint"
	other := "readers:\n  - {tool: other, kind: entries, files: [other.yaml]}\n"
	for name, c := range map[string]struct {
		rows            string
		preset, refused bool
	}{
		"no row":          {rows: other, refused: true},
		"a count-only":    {rows: other + "  - {tool: golangci-lint, kind: count-only, counted: {ignore_patterns: [.lintignore], ignore_flags: [--ignore-path]}}\n", refused: true},
		"a no-config":     {rows: other + "  - {tool: golangci-lint, kind: no-config}\n", refused: true},
		"a reading row":   {rows: other + "  - {tool: golangci-lint, kind: entries, files: [.golangci.yml]}\n"},
		"it has a preset": {rows: other, preset: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorld(t, "package wrap\n")
			assets := fixtureAssets(t)
			assets[coreapi.ReadersFile] = asJSON(c.rows)
			w.SeedAssets(assets)
			p := porttest.NewStandinPlugin()
			p.Facts.Name, p.Facts.Tool, p.Facts.Extends = tool, tool, true
			if c.preset {
				buildsText(p, standinBuild(false), "a\n")
			} else {
				p.Facts.Build = nil
				p.Facts.Provides = slices.DeleteFunc(p.Facts.Provides, func(o plugin.Op) bool { return o == plugin.OpBuild })
			}
			ref := model.PluginRef{Name: tool, Version: "1.0.0"}
			w.PluginsOf().Install(string(ask.Root), ref, p)
			w.SeedBundles(string(ask.Root), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle, Read: proveBundle}})
			got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if !c.refused {
				if err != nil || got.Fingerprint == "" {
					t.Fatalf("PlanRelease: fingerprint %q, refused %v, %v; want a release to write", got.Fingerprint, got.Refused, err)
				}
				return
			}
			r, ok := errors.AsType[*release.Refusal](err)
			if !ok || !strings.Contains(r.Msg, tool+" 1.0.0 of "+tool) || !strings.Contains(r.Hint, "writes a preset") {
				t.Errorf("PlanRelease: fingerprint %q, %v; want the plugin refused by name and tool", got.Fingerprint, err)
			}
		})
	}
}
