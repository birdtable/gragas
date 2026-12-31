package run_test

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// rooting is a change that offers one file at the root, with a plan of one
// file, or with nothing to write until the offer is taken.
type rooting struct {
	change
	nothing, took bool
}

func (c *rooting) Preview(ctx context.Context) (coreapi.Outcome, bool) {
	if c.nothing && !c.took {
		return coreapi.Outcome{Word: model.Done, Nothing: true}, false
	}
	return c.change.Preview(ctx)
}

func (c *rooting) RootOffers() []model.RootOffer {
	if c.took {
		return nil
	}
	return []model.RootOffer{{Tool: "standin", Name: "standin.conf"}}
}

func (c *rooting) TakeRoot(model.RootOffer) { c.took = true }

// TestTheFileAtTheRootIsAskedBeforeThePlanAndOnlyAtATerminal: a person is
// asked once, only a yes takes the file, and a run nobody answers takes none,
// a project with nothing else to write too. Risk: a file added with no yes,
// or a project set up already that is never asked.
func TestTheFileAtTheRootIsAskedBeforeThePlanAndOnlyAtATerminal(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		nothing, ask, apply bool
		answers             []string
		took                bool
		asked               int
	}{
		"yes":                  {ask: true, answers: []string{"y", "n"}, took: true, asked: 2},
		"enter":                {ask: true, answers: []string{"", "n"}, asked: 2},
		"end of input":         {ask: true, asked: 2},
		"nobody to ask":        {},
		"given --apply":        {ask: true, apply: true},
		"nothing else, yes":    {nothing: true, ask: true, answers: []string{"yes", "n"}, took: true, asked: 2},
		"nothing else, no":     {nothing: true, ask: true, answers: []string{"n"}, asked: 1},
		"nothing, nobody asks": {nothing: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := &host{answers: row.answers}
			c := &rooting{nothing: row.nothing}
			run.Run(t.Context(), h, plan(c, func(p *run.Plan) { p.Ask, p.Applying = row.ask, row.apply }))
			if c.took != row.took || len(h.asked) != row.asked {
				t.Errorf("took %v and asked %q, want %v and %d questions", c.took, h.asked, row.took, row.asked)
			}
		})
	}
}
