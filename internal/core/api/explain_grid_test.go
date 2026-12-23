package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// explainGridWorld is presetWorldFiles' book with go.errors.1 active, whose
// one binding is lint-a's wrap-errors, the contract's schemas seeded, and the
// proof grid at book/proof/grid.json made of cells for that binding: grid
// gives them from the binding's text. A nil grid seeds no grid file.
func explainGridWorld(t *testing.T, grid func(text string, rung int) string) (*porttest.World, model.Root) {
	t.Helper()
	more := map[string]string{"book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n"}
	w, root := presetWorldFiles(t, strings.ReplaceAll(presetRules, "status: proposed", "status: active"), more)
	w.SeedSchemas("v3/document-grid.schema.json")
	w.SeedAssets(realContractSchemas(t))
	if grid == nil {
		return w, root
	}
	rep, err := coreapi.LoadBook(context.Background(), w.Ports(), root)
	if err != nil || rep.Dir != "book" {
		t.Fatalf("LoadBook: dir %q, %v", rep.Dir, err)
	}
	r := rep.Book.Rules[0]
	b := r.Bindings[0]
	more["book/"+proof.Path] = grid(proof.BindingText(b.Ref(r.ID)), int(b.Rung))
	w2, root2 := presetWorldFiles(t, strings.ReplaceAll(presetRules, "status: proposed", "status: active"), more)
	w2.SeedSchemas("v3/document-grid.schema.json")
	w2.SeedAssets(realContractSchemas(t))
	return w2, root2
}

// encoded is the grid document of cells, as the contract writes it.
func encoded(t *testing.T, cells ...model.Cell) string {
	t.Helper()
	data, err := contract.EncodeGrid(model.ProofGrid{Cells: cells})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestExplainReadsTheRulebooksProofGridAndShowsItsCells: explain derives the
// standing from the grid in the rulebook's folder and gives each binding the
// cells behind its proof. A pass makes the rule enforced; a fail marks it
// unproven and the cell says so; a not run names its reason. With no grid the
// rule reads as it always has, planned and unproven, with no cells. Risk: an
// explain that still passes the empty grid, or that shows a truth with no
// cell behind it. The pass and the fail are cells of today's inputs, as prove
// wrote them, or explain would read them as old.
func TestExplainReadsTheRulebooksProofGridAndShowsItsCells(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cell     func(text string, rung int) model.Cell
		standing string
		proof    model.Truth
	}{
		"no grid": {nil, "planned, unproven", model.TruthNotRun},
		"not run": {func(text string, rung int) model.Cell {
			return model.Cell{Binding: text, ToolVersion: "1.4.0", Result: model.TruthNotRun, Rung: rung, Level: model.RunPair, Reason: model.ReasonToolMissing}
		}, "planned, unproven", model.TruthNotRun},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var grid func(string, int) string
			if tc.cell != nil {
				grid = func(text string, rung int) string { return encoded(t, tc.cell(text, rung)) }
			}
			w, root := explainGridWorld(t, grid)
			e, err := coreapi.ExplainRule(context.Background(), w.Ports(), root, "go.errors.1", coreapi.ExplainAsk{Contracts: w.Ports().Schema})
			if err != nil || len(e.Rules) != 1 || len(e.Rules[0].Bindings) != 1 {
				t.Fatalf("explained %+v, %v", e, err)
			}
			r := e.Rules[0]
			h := model.Held{Rule: r.Rule, Standing: r.Standing, Marks: r.Marks}
			if h.String() != tc.standing {
				t.Errorf("standing %q, want %q", h.String(), tc.standing)
			}
			b := r.Bindings[0]
			if b.Proof != tc.proof {
				t.Errorf("proof %s, want %s", b.Proof, tc.proof)
			}
			if tc.cell == nil {
				if b.Cells != nil {
					t.Errorf("cells %+v with no grid", b.Cells)
				}
				return
			}
			want := tc.cell("", int(b.Rung))
			if len(b.Cells) != 1 || b.Cells[0].ToolVersion != "1.4.0" || b.Cells[0].Result != want.Result || b.Cells[0].Reason != want.Reason || b.Cells[0].Level != model.RunPair {
				t.Errorf("cells %+v, want the one cell %+v", b.Cells, want)
			}
		})
	}
}

// TestExplainShowsAProofOfTodaysInputs: a pass makes the rule enforced, and a
// fail leaves it unproven and says so.
// Risk: an explain that reads every cell as old.
func TestExplainShowsAProofOfTodaysInputs(t *testing.T) {
	t.Parallel()
	proved := provedGrid(t, proveRules(), nil)
	for result, standing := range map[model.Truth]string{model.TruthPass: "enforced", model.TruthFail: "planned, unproven"} {
		t.Run(string(result), func(t *testing.T) {
			t.Parallel()
			grid := strings.Replace(proved, `"pass"`, `"`+string(result)+`"`, 1)
			pw := newProveWorld(t, proveRules(), map[string]string{proveGrid: grid})
			r := explainProved(t, pw).Rules[0]
			h := model.Held{Rule: r.Rule, Standing: r.Standing, Marks: r.Marks}
			b := r.Bindings[0]
			if h.String() != standing || b.Proof != result || len(b.Cells) != 1 || b.Cells[0].Result != result || b.Cells[0].Reason != "" {
				t.Errorf("standing %q, proof %s, cells %+v; want %q and %s as written", h.String(), b.Proof, b.Cells, standing, result)
			}
		})
	}
}

// TestExplainRefusesAProofGridItCannotRead: a grid that fails its contract,
// and a grid where no contract reader was given, are refused, never read as
// the empty grid.
func TestExplainRefusesAProofGridItCannotRead(t *testing.T) {
	t.Parallel()
	w, root := explainGridWorld(t, func(string, int) string { return `{"not":"a grid"}` })
	_, err := coreapi.ExplainRule(context.Background(), w.Ports(), root, "go.errors.1", coreapi.ExplainAsk{Contracts: w.Ports().Schema})
	if err == nil || !strings.Contains(err.Error(), "read book/"+proof.Path) {
		t.Errorf("a grid that fails its contract: err = %v, want refused by its path", err)
	}
	w, root = explainGridWorld(t, func(text string, rung int) string {
		return encoded(t, model.Cell{Binding: text, ToolVersion: "1.4.0", Result: model.TruthPass, Rung: rung, Level: model.RunPair})
	})
	_, err = coreapi.ExplainRule(context.Background(), w.Ports(), root, "go.errors.1", coreapi.ExplainAsk{})
	if err == nil || !strings.Contains(err.Error(), "reads no contract document") {
		t.Errorf("no contract reader: err = %v, want refused", err)
	}
	if errors.Is(err, coreapi.ErrNoBook) {
		t.Errorf("err = %v, the rulebook is there", err)
	}
}
