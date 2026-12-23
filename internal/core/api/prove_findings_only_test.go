package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestProveRunsAPluginThatServesFindingsAndNoPreset: the tool of a plugin with
// no preset is served: its bare binding is proved with no config, and the tool
// is not named as one no plugin serves.
func TestProveRunsAPluginThatServesFindingsAndNoPreset(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, strings.Replace(proveRules(), "        value: true\n", "", 1), nil)
	pw.standin.Facts.Preset = nil

	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Unserved) != 0 || len(got.Unconfigured) != 0 {
		t.Errorf("unserved = %q, unconfigured = %q, want none", got.Unserved, got.Unconfigured)
	}
	if got.Word != model.Done || len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
		t.Errorf("word %s (%s), cells %+v, want done with the one cell passed", got.Word, got.Why, got.Cells)
	}
}

// TestABindingOnlyAConfigSaysIsNotRunWithNoPreset: a binding with a value has
// no case where its plugin writes no preset, and prove, prove --show and check
// give the one reason.
func TestABindingOnlyAConfigSaysIsNotRunWithNoPreset(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	pw.standin.Facts.Preset = nil
	says := func(of string, found []model.GateFinding) {
		t.Helper()
		if !slices.ContainsFunc(found, func(f model.GateFinding) bool {
			return strings.Contains(f.Msg, "not run: the plugin of lint-a writes no preset")
		}) {
			t.Errorf("%s findings = %+v, want the reason", of, found)
		}
	}

	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Findings || len(got.Cells) != 0 || len(got.Unconfigured) != 1 || len(got.Unserved) != 0 {
		t.Errorf("word %s, cells %+v, unconfigured %q, unserved %q", got.Word, got.Cells, got.Unconfigured, got.Unserved)
	}
	says("prove", got.Findings)
	shown, err := coreapi.ProveShow(t.Context(), pw.ports, pw.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	says("prove --show", shown.Findings)
	says("check", proofCheck(t, pw.w, pw.root, true).Proof)
}

// bareRules is proveRules with a binding that needs no config.
func bareRules() string {
	return strings.Replace(proveRules(), "        value: true\n", "", 1)
}

// provedBare is the grid prove writes for bareRules under a plugin with no
// preset.
func provedBare(t *testing.T) string {
	t.Helper()
	pw := newProveWorld(t, bareRules(), nil)
	pw.standin.Facts.Preset = nil
	if got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true)); err != nil || got.Word != model.Done || len(got.Cells) != 1 {
		t.Fatalf("prove: %v, %+v, want done with one cell", err, got)
	}
	return read(t, pw.w, pw.root, proveGrid)
}

// TestCheckSaysAProofIsOldOfAPluginWithNoPreset: a changed example ages the
// cell of a plugin with no preset as it ages any other. Risk: an old pass
// read as the book's.
func TestCheckSaysAProofIsOldOfAPluginWithNoPreset(t *testing.T) {
	t.Parallel()
	grid := provedBare(t)
	for name, tc := range map[string]struct {
		good  string
		stale bool
	}{
		"the same":          {"package x\n", false},
		"a changed example": {"package y\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newProveWorld(t, bareRules(), map[string]string{proveGrid: grid, "book/pairs/go.errors.1/1/good.go": tc.good})
			pw.standin.Facts.Preset = nil
			out := proofCheck(t, pw.w, pw.root, true)
			older := slices.ContainsFunc(out.Proof, func(f model.GateFinding) bool {
				return strings.Contains(f.Msg, "older than what it was proven on")
			})
			if older != tc.stale || (!tc.stale && len(out.Proof) != 0) {
				t.Errorf("proof findings %+v, want stale %v", out.Proof, tc.stale)
			}
			if slices.ContainsFunc(out.Unavailable, func(u model.Unavailable) bool { return strings.Contains(u.Name, "proof") }) {
				t.Errorf("unavailable %+v, want the age compared", out.Unavailable)
			}
		})
	}
}

// TestProveDropsTheOldCellOfABindingThatNowNeedsAConfig: a binding with a
// value was proved by a plugin with a preset; the plugin that has none now
// cannot run it, and the old pass is not kept as its proof.
func TestProveDropsTheOldCellOfABindingThatNowNeedsAConfig(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), map[string]string{proveGrid: provedGrid(t, proveRules(), nil)})
	pw.standin.Facts.Preset = nil
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if grid := read(t, pw.w, pw.root, proveGrid); strings.Contains(grid, "go.errors.1#") {
		t.Errorf("word %s, grid:\n%s\nwant no cell of the binding", got.Word, grid)
	}
}

// TestProveIsNotReadyWhereAToolIsUnservedBesideAnUnconfiguredOne: a binding
// that needs a config does not make a run of nothing ready where another
// tool has no plugin.
func TestProveIsNotReadyWhereAToolIsUnservedBesideAnUnconfiguredOne(t *testing.T) {
	t.Parallel()
	rules := strings.Replace(proveRules(), "  - id: go.errors.2\n", strings.ReplaceAll(secondBoundRule, "lint-a", "lint-b")+"  - id: go.errors.2\n", 1)
	_, pairs := twoBoundRules()
	pw := newProveWorld(t, rules, pairs)
	pw.standin.Facts.Preset = nil
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.NotReady || len(got.Unconfigured) != 1 || !slices.Equal(got.Unserved, []string{"lint-b"}) {
		t.Errorf("word %s (%s), unconfigured %q, unserved %q, want not ready", got.Word, got.Why, got.Unconfigured, got.Unserved)
	}
}
