package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// provedGrid is the grid an apply of prove writes over the prove world of
// rules and more, held to the rules only names.
func provedGrid(t *testing.T, rules string, more map[string]string, only ...string) string {
	t.Helper()
	pw := newProveWorld(t, rules, more)
	pw.steps.bad = "errors.go:1:wrap-errors:wrap the error\n"
	ask := proveAsk(pw.root, true)
	ask.Only = only
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done {
		t.Fatalf("the grid to judge is %+v, want done", got)
	}
	return read(t, pw.w, pw.root, proveGrid)
}

// TestCheckSaysAProofIsOlderThanWhatItWasProvenOn: a grid prove wrote is
// clean on the same book and plugin, at any level, whether every rule was
// proven or one by name. A changed pair, plugin version, bundle or preset ends check on findings, naming the binding, though each cell still says
// pass. Risk: a pass proven on something else read as the book's.
func TestCheckSaysAProofIsOlderThanWhatItWasProvenOn(t *testing.T) {
	t.Parallel()
	rules, pairs := twoBoundRules()
	grid := provedGrid(t, rules, pairs)
	named := provedGrid(t, rules, pairs, "go.errors.3")
	with := func(path, data string) map[string]string {
		more := map[string]string{proveGrid: grid}
		maps.Copy(more, pairs)
		if path != "" {
			more[path] = data
		}
		return more
	}
	same := newProveWorld(t, rules, with("", ""))
	byName := newProveWorld(t, rules, with(proveGrid, named))
	pair := newProveWorld(t, rules, with("book/pairs/go.errors.1/1/good.go", "package y\n"))
	version := newProveWorldAt(t, "lint-a", "1.0.1", rules, with("", ""))
	bundle := newProveWorld(t, rules, with("", ""))
	bundle.w.SeedBundles(string(bundle.root), map[model.PluginRef]model.PluginBundle{{Name: "standin-lint-a", Version: "1.0.0"}: {Locked: "sha256:" + model.Digest(strings.Repeat("c2", 32))}})
	preset := newProveWorld(t, rules, with("", ""))
	write := preset.standin.OnPreset
	preset.standin.OnPreset = func(in plugin.PresetRequest) (plugin.PresetResponse, error) {
		out, err := write(in)
		for i := range out.Files {
			out.Files[i].Text += "# another line\n"
		}
		return out, err
	}
	for name, tc := range map[string]struct {
		pw    proveWorld
		stale bool
	}{
		"the same":       {same, false},
		"proved by name": {byName, false},
		"a pair":         {pair, true},
		"the plugin":     {version, true},
		"the bundle":     {bundle, true},
		"the preset":     {preset, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := proofCheck(t, tc.pw.w, tc.pw.root, true)
			if !tc.stale {
				if len(out.Proof) != 0 {
					t.Fatalf("proof findings %+v, want none", out.Proof)
				}
				return
			}
			// one changed pair ages both cells: they share the tool's folders
			if len(out.Proof) != 2 {
				t.Fatalf("proof findings %+v, want one a binding", out.Proof)
			}
			for _, f := range out.Proof {
				if f.Kind != model.GateProofNotRun || !strings.Contains(f.Msg, "older than what it was proven on") || f.Fix != "gragas prove --apply" {
					t.Errorf("finding %+v, want the binding's proof said to be old", f)
				}
			}
		})
	}
}

// TestCheckSaysAToolWhoseProofAgeItDidNotCompare: no plugin serves the tool
// the grid's cell is of, so check says once that it compared nothing for it,
// and finds nothing: silence would read as up to date.
func TestCheckSaysAToolWhoseProofAgeItDidNotCompare(t *testing.T) {
	t.Parallel()
	grid := provedGrid(t, proveRules(), nil)
	pw := newProveWorldServing(t, "lint-b", proveRules(), map[string]string{proveGrid: grid})
	out := proofCheck(t, pw.w, pw.root, true)
	var said []string
	for _, u := range out.Unavailable {
		if strings.Contains(u.Name, "proof") {
			said = append(said, u.Name+": "+u.Reason)
		}
	}
	if len(out.Proof) != 0 || len(said) != 1 || !strings.Contains(said[0], "lint-a") || !strings.Contains(said[0], "not compared") {
		t.Fatalf("findings %+v, said %q; want no finding and lint-a said once as not compared", out.Proof, said)
	}
}
