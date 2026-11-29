package explain

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheLeadIsATableWithTheEntryColumn: a tool, a
// target and a key share the entry cell, as the first column of the table.
// Term escapes every field alike, so the column carries no flag.
func TestTheLeadIsATableWithTheEntryColumn(t *testing.T) {
	t.Parallel()
	e := model.Explained{Rules: []model.ExplainedRule{{Rule: "go.errors.1", Bindings: []model.ExplainedBinding{{Tool: "fake-tool", Key: "errcheck"}}}}}
	for _, b := range lead(e) {
		if tbl, ok := b.(model.Table); ok {
			if tbl.Columns[0].Title != "entry" {
				t.Errorf("first column %+v is not the entry column", tbl.Columns[0])
			}
			return
		}
	}
	t.Fatal("no table")
}

// TestTheLeadSaysWhyADemotedRuleIsProposed: a reason in Demoted is one note
// below the rule's heading; a rule never demoted has no such note.
func TestTheLeadSaysWhyADemotedRuleIsProposed(t *testing.T) {
	t.Parallel()
	notes := func(r model.ExplainedRule) []string {
		var out []string
		for _, b := range lead(model.Explained{Rules: []model.ExplainedRule{r}}) {
			if n, ok := b.(model.Note); ok {
				out = append(out, n.Text)
			}
		}
		return out
	}
	if got := notes(model.ExplainedRule{Rule: "go.errors.2", Status: model.Proposed, Demoted: "its only source is private"}); len(got) == 0 || got[0] != "demoted to proposed: its only source is private" {
		t.Errorf("notes = %q, want the reason first", got)
	}
	if got := notes(model.ExplainedRule{Rule: "go.errors.2", Status: model.Proposed}); len(got) != 1 || got[0] != "bound to no tool entry" {
		t.Errorf("notes of a rule never demoted = %q", got)
	}
}
