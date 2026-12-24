package proof_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// ownBook is a book of one rule with two bindings of gragas: the first it computes, with no pair, and the second a
// recorded run shows.
func ownBook(tested ...model.Version) model.Book {
	b := model.Book{Rules: []model.Rule{{ID: "a.b.1", Status: model.Active, Bindings: []model.Binding{
		{Tool: "gragas", Target: "go", Key: "tracked-files", Severity: "error", RunPoint: "commit"},
		{Tool: "gragas", Target: "go", Key: "record-restore", Value: "restore", Severity: "error", RunPoint: "push", Pair: 1, PairPath: ".gragas/runs/a/record.jsonl"},
	}}}}
	if len(tested) > 0 {
		b.Identity.Tested = &model.Tested{Tools: tested}
	}
	return b
}

// ownCell is a passing cell of the binding at n of b, judged by the way of judging version.
func ownCell(b model.Book, n int, version string) model.Cell {
	r := b.Rules[0]
	return model.Cell{Binding: proof.BindingText(r.Bindings[n].Ref(r.ID)), Tool: "gragas", ToolVersion: version, Result: model.TruthPass, Level: model.RunPair}
}

// TestOnlyACellOfARecordedRunProvesABindingOfGragas holds the two kinds of binding of gragas apart in one book.
// Risk: a rule reads as proven where no example of it was ever judged.
func TestOnlyACellOfARecordedRunProvesABindingOfGragas(t *testing.T) {
	t.Parallel()
	own, linter := model.Version{Name: "gragas", Version: proof.Judging}, model.Version{Name: "lint", Version: "1"}
	const computes, outside, short = "gragas computes it, no pair is run", "the tested set names no version of gragas", "it has no cell under gragas " + proof.Judging
	for _, c := range []struct {
		name               string
		tested             []model.Version
		at                 int
		version            string
		computed, recorded model.Truth
		says               []string
	}{
		{"its cell, with gragas in the set", []model.Version{linter, own}, 1, proof.Judging, model.TruthNotRun, model.TruthPass, []string{computes}},
		{"a cell of another way of judging", []model.Version{own}, 1, "judging-0", model.TruthNotRun, model.TruthNotRun, []string{computes, short}},
		{"no cell", []model.Version{own}, -1, "", model.TruthNotRun, model.TruthNotRun, []string{computes, short}},
		{"a cell of the computed one", []model.Version{own}, 0, proof.Judging, model.TruthNotRun, model.TruthNotRun, []string{computes, short}},
		{"a set without gragas", []model.Version{linter}, 1, proof.Judging, model.TruthNotRun, model.TruthNotRun, []string{outside, outside}},
		{"no set, its cell", nil, 1, proof.Judging, "", model.TruthPass, nil},
		{"no set, a cell of the computed one", nil, 0, proof.Judging, model.TruthNotRun, "", []string{computes}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := ownBook(c.tested...)
			var cells []model.Cell
			if c.at >= 0 {
				cells = append(cells, ownCell(b, c.at, c.version))
			}
			r := b.Rules[0]
			got := proof.Truths(b, cells)
			if first, second := got[r.Bindings[0].Ref(r.ID)], got[r.Bindings[1].Ref(r.ID)]; first != c.computed || second != c.recorded {
				t.Errorf("the truths are %q and %q, want %q and %q", first, second, c.computed, c.recorded)
			}
			found := proof.Classify(nil, b, cells)
			if len(found) != len(c.says) {
				t.Fatalf("found %+v, want %d", found, len(c.says))
			}
			for i, f := range found {
				if f.Kind != model.GateProofNotRun || !strings.Contains(f.Msg, c.says[i]) || f.Fix == "" {
					t.Errorf("finding %d is %+v, want one not run that says %q", i, f, c.says[i])
				}
			}
			behind := proof.Behinds(b, cells)[r.Bindings[0].Ref(r.ID)]
			if behind.Computed != slices.Contains(c.says, computes) || len(behind.Cells) > 0 || len(behind.Missing) > 0 {
				t.Errorf("behind the computed one stands %+v", behind)
			}
		})
	}
}

// TestIsRecordedReadsTheBindingItself: the tool, the rung and the entry decide together, and no rule's name does.
// Risk: a tool's own entry of such a name is taken for one of gragas and asked for no pair.
func TestIsRecordedReadsTheBindingItself(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		b    model.Binding
		want bool
	}{
		{"an entry of gragas", model.Binding{Tool: "gragas", Key: "record-restore"}, true},
		{"a judge gragas does not have", model.Binding{Tool: "gragas", Key: "record-unheard-of"}, true},
		{"another entry of gragas", model.Binding{Tool: "gragas", Key: "tracked-files"}, false},
		{"the word further on", model.Binding{Tool: "gragas", Key: "a-record-restore"}, false},
		{"another tool", model.Binding{Tool: "lint", Key: "record-restore"}, false},
		{"another rung", model.Binding{Tool: "gragas", Key: "record-restore", Rung: 2}, false},
	} {
		if got := proof.IsRecorded(c.b); got != c.want {
			t.Errorf("%s: IsRecorded = %v, want %v", c.name, got, c.want)
		}
	}
}
