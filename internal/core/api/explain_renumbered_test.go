package coreapi_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestExplainOfARulesOldIDShowsItUnderItsNewID: the release, read from its
// tables, says which id a rule had before it was renumbered. Planted failure:
// the release loses the old id, and explain knows no rule by it.
func TestExplainOfARulesOldIDShowsItUnderItsNewID(t *testing.T) {
	t.Parallel()
	const old = "go.errors.99"
	e := explainWorldOfBook(t, func(doc *model.Book) {
		for i := range doc.Rules {
			if doc.Rules[i].ID == untooled {
				doc.Rules[i].Aliases = []model.RuleID{old}
			}
		}
	}, func(map[string]string) {})

	got, err := e.explain(t, "", old)
	if err != nil {
		t.Fatalf("explain %s = %v, want the rule", old, err)
	}
	if got.Asked != old || got.Rule != untooled || got.Says == nil || got.Says.Rule != untooled {
		t.Errorf("explained %+v, want %s shown as %s", got, old, untooled)
	}
}
