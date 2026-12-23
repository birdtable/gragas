package proof_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestNamedNamesEachCellsBindingByTheDigestMatch: a cell of a binding the book
// holds is named by rule, tool, target and entry; a cell of a binding since
// changed has none of the four, whatever it said before, and the cells given
// are left as they were. Planted failure: the names a cell already holds kept,
// so a changed binding inherits the old pass.
func TestNamedNamesEachCellsBindingByTheDigestMatch(t *testing.T) {
	t.Parallel()
	b := model.Binding{Tool: "eslint", Target: "source", Key: "no-var", Severity: model.SeverityError, Rung: 2}
	old := b
	old.Severity = model.SeverityOff
	book := model.Book{Rules: []model.Rule{{ID: "ts.a.1", Bindings: []model.Binding{b}}}}
	held := model.Cell{Binding: proof.BindingText(b.Ref("ts.a.1")), Result: model.TruthPass}
	changed := model.Cell{Binding: proof.BindingText(old.Ref("ts.a.1")), Result: model.TruthPass,
		Rule: "ts.a.1", Tool: "eslint", Target: "source", Entry: "no-var"}
	given := []model.Cell{held, changed}

	got := proof.Named(book, given)

	want := []model.Cell{held, {Binding: changed.Binding, Result: model.TruthPass}}
	want[0].Rule, want[0].Tool, want[0].Target, want[0].Entry = "ts.a.1", "eslint", "source", "no-var"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Named = %+v; want %+v", got, want)
	}
	if given[0] != held || given[1] != changed {
		t.Errorf("the cells given are now %+v", given)
	}
}
