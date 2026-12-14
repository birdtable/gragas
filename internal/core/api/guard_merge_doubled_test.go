package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAMergeRefusesAnEntryWrittenTwiceThatRuleNewDidNotMake: both sides
// take go.errors.1, each with a decision or a source written into the book;
// the merge holds the entry twice and the later rule apart. A slug rule new
// made from the id is let through for gragas rule renumber to settle; one
// the person chose is refused, naming the entry. Planted failure: a check of
// renumberedBy that reads only the entity's kind, or the citation alone, lets
// the person's slug through as rule new's.
func TestAMergeRefusesAnEntryWrittenTwiceThatRuleNewDidNotMake(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		kind, slug string
		refused    bool
	}{
		{"decision", "errors-policy", true},
		{"decision", "decide-go-errors-1", false},
		{"source", "errors-guide", true},
		{"source", "own-go-errors-1", false},
	} {
		t.Run(c.kind+"/"+c.slug, func(t *testing.T) {
			t.Parallel()
			side := func(statement, title string) model.Book {
				r := model.Rule{ID: "go.errors.1", Statement: statement, Strength: model.Must, Status: model.Proposed, Origin: model.Authored}
				b := model.Book{}
				if c.kind == "decision" {
					r.Reasoning = &model.Reasoning{Decision: c.slug}
					b.Decisions = []model.Decision{{Slug: c.slug, Title: title, Text: "x", Who: "a person", Date: "2026-11-29"}}
				} else {
					r.Sources = []model.Citation{{Ref: c.slug, Backs: model.BacksStatement}}
					b.Sources = []model.Source{{Slug: c.slug, Kind: model.SourceOwnDecision, Title: title, Locator: "decide-go-errors-1"}}
				}
				b.Rules = []model.Rule{r}
				return b
			}
			ours, theirs := side("ours", "Errors are wrapped"), side("theirs", "Errors are named")
			merged := ours
			merged.Decisions = append(append([]model.Decision{}, ours.Decisions...), theirs.Decisions...)
			merged.Sources = append(append([]model.Source{}, ours.Sources...), theirs.Sources...)
			merged.Clashed = theirs.Rules
			s := &staged{ctx: t.Context(), n: theStaged(), before: ours, after: merged}
			g, why, _, err := s.mergedFields(model.Guard{}, model.Book{}, theirs)
			if err != nil {
				t.Fatal(err)
			}
			entity := c.kind + ":" + c.slug
			named := strings.Contains(why, "both sides add "+entity) && len(g.Changes) == 1 && g.Changes[0].Entity == entity
			if named != c.refused {
				t.Errorf("refused naming %s = %v, want %v: %q, %+v", entity, named, c.refused, why, g.Changes)
			}
		})
	}
}
