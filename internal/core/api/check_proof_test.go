package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// proofCheckWorld is the prove world with rules as its rule file and the
// proof grid of the cells cell gives for its one binding, each with the inputs
// an apply of prove keys it by there. A nil cell is the preset book instead,
// which has no tested set, and no grid file.
func proofCheckWorld(t *testing.T, rules string, cell func(text string, rung int) model.Cell) (*porttest.World, model.Root) {
	t.Helper()
	if cell == nil {
		w, root := presetWorldFiles(t, rules, map[string]string{"book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n"})
		w.SeedSchemas("v2/document-grid.schema.json")
		w.SeedAssets(realContractSchemas(t))
		return w, root
	}
	first := newProveWorld(t, rules, nil)
	proved, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true))
	if err != nil || len(proved.Cells) != 1 {
		t.Fatalf("prove: %v, cells %+v", err, proved.Cells)
	}
	rep, err := coreapi.LoadBook(context.Background(), first.ports, first.root)
	if err != nil || len(rep.Findings) > 0 {
		t.Fatalf("LoadBook: %v, findings %v", err, rep.Findings)
	}
	r := rep.Book.Rules[0]
	b := r.Bindings[0]
	made := cell(proof.BindingText(b.Ref(r.ID)), int(b.Rung))
	made.Inputs = proved.Cells[0].Inputs
	pw := newProveWorld(t, rules, map[string]string{proveGrid: encoded(t, made)})
	return pw.w, pw.root
}

// proofCheck runs CheckRulebook over w at root with no base ref: the proof
// grid is judged before the gate refuses for want of one.
func proofCheck(t *testing.T, w *porttest.World, root model.Root, contracts bool) model.RulebookCheck {
	t.Helper()
	p := w.Ports()
	ask := coreapi.CheckAsk{Root: root, OpenHistory: func() (port.History, error) { return p.History, nil }}
	if contracts {
		ask.Contracts = p.Schema
	}
	out, _, err := coreapi.CheckRulebook(context.Background(), p, ask)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestCheckInARulebookListsTheProofFindingsAtTheirRule: check judges the
// rulebook's own grid with proof.Classify and places each finding at its
// rule's line in the rule file, so SARIF can point at it. A pass on a paired
// binding is clean; a fail and a not run are each one finding; a binding with
// no pair is named once the book has a grid, and a book with no grid and no
// tested set has no proof findings. The proof findings end the check on
// findings, and "proof marks" is no longer said to be unavailable.
func TestCheckInARulebookListsTheProofFindingsAtTheirRule(t *testing.T) {
	t.Parallel()
	at := func(r model.Truth, why model.Reason) func(string, int) model.Cell {
		return func(text string, rung int) model.Cell {
			return model.Cell{Binding: text, ToolVersion: "2.5.0", Result: r, Rung: rung, Level: model.RunPair, Reason: why}
		}
	}
	for name, tc := range map[string]struct {
		rules string
		cell  func(string, int) model.Cell
		want  []model.GateKind
	}{
		"clean: a pass":           {proveRules(), at(model.TruthPass, ""), nil},
		"a fail":                  {proveRules(), at(model.TruthFail, ""), []model.GateKind{model.GateProofFailing}},
		"a not run":               {proveRules(), at(model.TruthNotRun, model.ReasonToolMissing), []model.GateKind{model.GateProofNotRun}},
		"clean: no pair, no grid": {presetRulesActive(), nil, nil},
		"no pair, and a grid":     {presetRulesActive(), at(model.TruthPass, ""), []model.GateKind{model.GateProofNoPair}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := proofCheckWorld(t, tc.rules, tc.cell)
			out := proofCheck(t, w, root, true)
			got := make([]model.GateKind, 0, len(out.Proof))
			for _, f := range out.Proof {
				got = append(got, f.Kind)
				if f.Entity != "rule:go.errors.1" || !strings.HasSuffix(f.File, ".yaml") || f.Line < 1 {
					t.Errorf("finding %+v, want it of go.errors.1 at its rule file and line", f)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("proof kinds = %q, want %q", got, tc.want)
			}
			if len(tc.want) > 0 && out.Word() != model.Findings {
				t.Errorf("word = %s, want findings", out.Word())
			}
			if doc := coreapi.CheckDoc(out, 50); len(doc.Proof) != len(tc.want) || doc.Proof == nil {
				t.Errorf("the document's proof = %v, want %d findings and never null", doc.Proof, len(tc.want))
			}
			for _, u := range out.Unavailable {
				if strings.Contains(u.Name, "proof") {
					t.Errorf("%q is still said to be unavailable", u.Name)
				}
			}
		})
	}
}

// TestCheckJudgesNoGridOfARulebookWithFindings: a rulebook with a finding is
// partial, so its grid is not judged, and the proof findings are said to be
// unavailable with why (cli.output.9), never an empty list taken as clean.
func TestCheckJudgesNoGridOfARulebookWithFindings(t *testing.T) {
	t.Parallel()
	w, root := proofCheckWorld(t, strings.Replace(presetRulesActive(), "    statement: Wrap an error.\n", "    statement: Wrap an error.\n    statement: Twice.\n", 1), nil)
	out := proofCheck(t, w, root, true)
	if len(out.Validation.Findings) == 0 {
		t.Fatal("the planted rule file has no finding")
	}
	if len(out.Proof) != 0 || !slices.ContainsFunc(out.Unavailable, func(u model.Unavailable) bool { return u.Name == "proof findings" }) {
		t.Errorf("proof %v, unavailable %v; want none judged and why", out.Proof, out.Unavailable)
	}
}

// TestCheckRefusesAGridItCannotRead: a grid there with no contract to read it
// by is an error, never the empty grid (refusal case, gates.plants.1).
func TestCheckRefusesAGridItCannotRead(t *testing.T) {
	t.Parallel()
	w, root := proofCheckWorld(t, proveRules(), func(text string, rung int) model.Cell {
		return model.Cell{Binding: text, ToolVersion: "2.5.0", Result: model.TruthPass, Rung: rung, Level: model.RunPair}
	})
	p := w.Ports()
	ask := coreapi.CheckAsk{Root: root, OpenHistory: func() (port.History, error) { return p.History, nil }}
	if _, _, err := coreapi.CheckRulebook(context.Background(), p, ask); err == nil || !strings.Contains(err.Error(), "proof grid") {
		t.Errorf("CheckRulebook with no contracts = %v, want the grid refused", err)
	}
}
