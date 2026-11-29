package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAMergeRefusesADecisionWrittenTwiceThatRuleNewDidNotMake: both sides
// take go.errors.1, each with a decision written into the book; the merge
// holds the decision twice and the later rule apart. A decision slug rule new
// made from the id is let through for gragas rule renumber to settle; one
// the person chose is refused, naming the decision. Planted failure: a check
// of renumberedBy that reads only the entity's kind lets the person's slug
// through as rule new's.
func TestAMergeRefusesADecisionWrittenTwiceThatRuleNewDidNotMake(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		slug    string
		refused bool
	}{
		{"errors-policy", true},
		{"decide-go-errors-1", false},
	} {
		t.Run(c.slug, func(t *testing.T) {
			t.Parallel()
			decision := func(title string) model.Decision {
				return model.Decision{Slug: c.slug, Title: title, Text: "x", Who: "a person", Date: "2026-11-29"}
			}
			rule := func(statement string) model.Rule {
				return model.Rule{ID: "go.errors.1", Statement: statement, Strength: model.Must, Status: model.Proposed,
					Origin: model.Authored, Reasoning: &model.Reasoning{Decision: c.slug}}
			}
			ours := model.Book{Rules: []model.Rule{rule("ours")}, Decisions: []model.Decision{decision("Errors are wrapped")}}
			theirs := model.Book{Rules: []model.Rule{rule("theirs")}, Decisions: []model.Decision{decision("Errors are named")}}
			merged := ours
			merged.Decisions = append(append([]model.Decision{}, ours.Decisions...), theirs.Decisions...)
			merged.Clashed = theirs.Rules
			s := &staged{ctx: t.Context(), n: theStaged(), before: ours, after: merged}
			g, why, _, err := s.mergedFields(model.Guard{}, model.Book{}, theirs)
			if err != nil {
				t.Fatal(err)
			}
			entity := "decision:" + c.slug
			named := strings.Contains(why, "both sides add "+entity) && len(g.Changes) == 1 && g.Changes[0].Entity == entity
			if named != c.refused {
				t.Errorf("refused naming %s = %v, want %v: %q, %+v", entity, named, c.refused, why, g.Changes)
			}
		})
	}
}
