package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// settledRules are two active rules that state wrap differently, for a
// decision that names the second.
func settledRules() string {
	return judgedRules(judgedBound("go.errors.1", "active", relatedTo2, judgedKey("source", "error", "")),
		judgedBound("go.errors.2", "active", relatedTo1, judgedKey("source", "warning", "")))
}

// settledPreset is what the judged plugin writes of the settled book.
const settledPreset = "go.errors.2 source wrap warning\n"

// TestExplainNamesThePresetOfTheWinnerAlone: explain says the winner's binding
// is in the preset, and the other's is in none. Risk: explain that says a check
// ships which the preset does not hold.
func TestExplainNamesThePresetOfTheWinnerAlone(t *testing.T) {
	t.Parallel()
	w, root, _ := judgedWorld(t, settledRules(), judgedDecision("go.errors.2"), plugin.TargetSource)
	for id, want := range map[string]string{"go.errors.1": "", "go.errors.2": "standin.conf"} {
		e, err := coreapi.ExplainRule(t.Context(), w.Ports(), root, id, coreapi.ExplainAsk{})
		if err != nil || len(e.Rules) != 1 || len(e.Rules[0].Bindings) != 1 {
			t.Fatalf("%s: explained %+v, %v", id, e, err)
		}
		if got := e.Rules[0].Bindings[0].Preset; got != want {
			t.Errorf("%s: the binding's preset is %q, want %q", id, got, want)
		}
	}
}

// TestAReleaseHoldsThePresetItsCheckJudged: the bundle of a settled book counts
// the winner's entry alone, where the other rule states the key at another
// target, and the release folder holds the bytes gragas preset writes. Risk: a
// release whose preset holds, or whose bundle counts, the statement the
// decision turned down.
func TestAReleaseHoldsThePresetItsCheckJudged(t *testing.T) {
	t.Parallel()
	rules := judgedRules(judgedBound("go.errors.1", "active", relatedTo2, judgedKey("config", "error", "")),
		judgedBound("go.errors.2", "active", relatedTo1, judgedKey("source", "warning", "")))
	w, root, _ := judgedWorld(t, rules, judgedDecision("go.errors.2"), plugin.TargetSource, plugin.TargetConfig)
	w.SeedAssets(map[string]string{"release/actions.json": actionsTable(t)})
	w.SeedBundles(string(root), map[model.PluginRef]model.PluginBundle{{Name: "standin", Version: "1.0.0"}: {Locked: proveBundle, Read: proveBundle}})
	applyPresets(t, w, root)
	b, err := coreapi.AssembleBundle(t.Context(), w.Ports(), coreapi.BundleAsk{
		Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-06"}, Released: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Presets) != 1 || b.Presets[0].Entries != 1 || len(b.Conflicts) != 0 {
		t.Errorf("the bundle has the presets %+v and the conflicts %+v, want one preset of one entry and none", b.Presets, b.Conflicts)
	}
	files, err := coreapi.PresetFolderOf(t.Context(), w.Ports(), root, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != pluginPresetFile || !strings.HasSuffix(string(files[0].Data), settledPreset) {
		t.Fatalf("the release folder's presets are %q, want %s ending in %q", files, pluginPresetFile, settledPreset)
	}
	if have := read(t, w, root, pluginPresetFile); have != string(files[0].Data) {
		t.Errorf("the release folder holds %q, and gragas preset writes %q", files[0].Data, have)
	}
}

// TestProveProvesThePresetItsCheckJudged: the preset prove runs a tool with is
// the one check judges: of a settled conflict, the winner's statement. Risk: a
// proof made with a preset that does not ship.
func TestProveProvesThePresetItsCheckJudged(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, settledRules(), judgedDecision("go.errors.2"))
	var rules [][]string
	pw.standin.OnPreset = func(r plugin.PresetRequest) (plugin.PresetResponse, error) {
		for _, e := range r.Entries {
			rules = append(rules, e.Rules)
		}
		return plugin.PresetResponse{Files: []plugin.PresetFile{{Path: "standin.conf", Text: "x\n"}}}, nil
	}
	if _, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false)); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || !slices.Equal(rules[0], []string{"go.errors.2"}) {
		t.Errorf("prove's preset holds the entries of %q, want go.errors.2's alone", rules)
	}
}

// TestAReleaseWithAConflictItsBundleLeavesOpenMakesNoProjectPreset: a bundle
// says no decision's winner, so a project's preset of a tool with two
// statements of one key is not ready, naming both rules and the release; with
// the two alike it is made. Risk: a project's lint file that lost a check its
// release ships, with nothing said.
func TestAReleaseWithAConflictItsBundleLeavesOpenMakesNoProjectPreset(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		severity mc.BindingSeverity
		refused  bool
	}{{"stated alike", "error", false}, {"stated differently", "warning", true}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, ask := releasePin(t, func(d *mc.BundleDocument) {
				d.Identity.Extends = nil
				for i := range d.Rules {
					if d.Rules[i].Origin == mc.OriginImported {
						d.Rules[i].Origin = mc.OriginAuthored
					}
				}
				one := d.Bindings[0]
				one.Rule, one.Tool, one.Key, one.TargetType, one.Value, one.Severity = "go.errors.1", "lint-a", "wrap", "source", canon.Bool(true), "error"
				two := one
				two.Rule, two.Severity = "go.layout.2", c.severity
				d.Bindings = []mc.Binding{one, two}
			}, nil)
			p := porttest.NewStandinPlugin()
			p.Facts.Tool, p.Facts.Extends = "lint-a", true
			p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf", Mark: true}
			w.PluginsOf().Install(string(l.Rulebook), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
			made, err := coreapi.LintRenderOf(t.Context(), w.Ports(), l, ask)
			if !c.refused {
				if err != nil || !strings.Contains(string(made), "wrap error") {
					t.Fatalf("the preset is %q, %v, want the one entry", made, err)
				}
				return
			}
			if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "lint-a source: wrap is set differently by go.errors.1 and go.layout.2 (severity), and the bundle of release 0.9.0 does not say which of them ships") {
				t.Errorf("the render gave %q, %v, want it not ready naming both rules and the release", made, err)
			}
		})
	}
}
