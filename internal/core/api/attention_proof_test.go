package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAttentionNamesTheUnprovenFromTheGrid: attention reads the rulebook's
// own proof grid, as explain does, and lists a rule whose binding the grid
// does not prove as an unproven binding: no grid at all, or a failing cell.
// A pass is clean. Risk: an unproven book that the attention list calls
// cared for, the one place a book with no proof says so (S13).
func TestAttentionNamesTheUnprovenFromTheGrid(t *testing.T) {
	t.Parallel()
	at := func(r model.Truth) func(string, int) model.Cell {
		return func(text string, rung int) model.Cell {
			return model.Cell{Binding: text, ToolVersion: "2.5.0", Result: r, Rung: rung, Level: model.RunPair, Reached: model.ProofIsolated}
		}
	}
	for name, tc := range map[string]struct {
		cell func(string, int) model.Cell
		want bool
	}{
		"no grid":       {nil, true},
		"a fail":        {at(model.TruthFail), true},
		"clean: a pass": {at(model.TruthPass), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := proofCheckWorld(t, proveRules(), tc.cell)
			got, err := coreapi.Attention(t.Context(), w.Ports(), root, w.Ports().Schema)
			if err != nil {
				t.Fatal(err)
			}
			unproven := slices.ContainsFunc(got.Items, func(i model.AttentionItem) bool {
				return i.Kind == model.AttentionUnproven && i.Rule == "go.errors.1" && i.Fix == "gragas explain go.errors.1"
			})
			if unproven != tc.want {
				t.Errorf("unproven binding of go.errors.1 listed = %v, want %v: %+v", unproven, tc.want, got.Items)
			}
		})
	}
}
