package lifecycle_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

// TestRenumberRefusesASlugOfTheLaterRuleItCannotMove: each slug the renumber
// would write, or a slug written twice the person chose, stops it with a
// refusal that names the slug. Risk: the renumber writes a second entry of a
// slug the book holds already, or moves the person's own entry.
func TestRenumberRefusesASlugOfTheLaterRuleItCannotMove(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, hint, msg string
		edit            func(*model.Book)
	}{
		{
			name: "the decision of the new id is in the book",
			hint: "remove or rename the decision decide-go-errors-5",
			msg:  "the decision decide-go-errors-5 is in the book already",
			edit: func(b *model.Book) {
				b.Decisions = append(b.Decisions, model.Decision{Slug: "decide-go-errors-5", Title: "Taken", Text: "x", Who: "a person", Date: "2026-11-29"})
			},
		},
		{
			name: "a source the person named is written twice",
			hint: "give the later of the two sources errors-guide a slug of its own",
			msg:  "the source errors-guide is written twice, and go.errors.1 cites it",
			edit: func(b *model.Book) {
				s := model.Source{Slug: "errors-guide", Kind: model.SourceOwnDecision, Title: "Errors guide", Locator: "decide-go-errors-1"}
				b.Sources = append(b.Sources, s, s)
				b.Clashed[0].Sources = append(b.Clashed[0].Sources, model.Citation{Ref: "errors-guide", Backs: model.BacksStatement})
			},
		},
		{
			name: "the source of the new id is in the book",
			hint: "remove or rename the source own-go-errors-5",
			msg:  "the source own-go-errors-5 is in the book already",
			edit: func(b *model.Book) {
				b.Sources = append(b.Sources, model.Source{Slug: "own-go-errors-5", Kind: model.SourceOwnDecision, Title: "Taken", Locator: "decide-go-errors-1"})
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := ownClash(true)
			c.edit(&b)
			_, err := lifecycle.PlanRuleRenumber(b, renumber("go.errors.1"), moment())
			refusal(t, err, c.hint, c.msg)
		})
	}
}
