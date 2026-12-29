package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestACellOfAnotherVersionOfAToolThatRanIsNotKept: with no tested set, a run
// proves each tool it serves at the one version it finds, so the cell of
// another version of that tool goes, and a tool that did not run keeps its
// cell.
//
// Risk: the grid holds two versions of one tool, and a release writes two
// rows its tested tools' key refuses.
func TestACellOfAnotherVersionOfAToolThatRanIsNotKept(t *testing.T) {
	t.Parallel()
	one := model.Binding{Tool: "lint-a", Target: "lint", Key: "one"}
	two := model.Binding{Tool: "lint-a", Target: "lint", Key: "two"}
	other := model.Binding{Tool: "lint-b", Target: "lint", Key: "three"}
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Bindings: []model.Binding{one, two, other}}}}
	cell := func(b model.Binding, version string) model.Cell {
		return model.Cell{Binding: proof.BindingText(b.Ref("go.a.1")), Tool: b.Tool, ToolVersion: version}
	}
	grid := []model.Cell{cell(one, "2.4.0"), cell(two, "2.4.0"), cell(other, "1.0.0")}
	got := provedElsewhere(book, []proof.Job{{Tool: "lint-a", Version: "2.5.0"}}, grid)
	var kept []model.CellKey
	for _, c := range got {
		kept = append(kept, c.Key())
	}
	if want := []model.CellKey{cell(other, "1.0.0").Key()}; !slices.Equal(kept, want) {
		t.Errorf("kept %v, want %v", kept, want)
	}
}
