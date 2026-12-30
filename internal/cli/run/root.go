package run

// The question about a file at the project's root that a tool takes by itself,
// asked before the plan: a yes adds the file to the plan, and nothing is
// written before the yes to that plan.

import (
	"context"
	"errors"
	"fmt"
	"io"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// A Rooter is a Changer whose plan may leave a file at the root to add.
type Rooter interface {
	// RootOffers are the files the plan made last could add.
	RootOffers() []model.RootOffer
	// TakeRoot has the plans from here on add offer's file.
	TakeRoot(offer model.RootOffer)
}

// askedRoots is out and ok, what Preview answered, after the questions about
// the files at the root: the plan made again where one was taken. A plan with
// nothing to write is asked about too, since the file may be all there is to
// add. The end of the input is a no.
func askedRoots(ctx context.Context, h Host, p Plan, out coreapi.Outcome, ok bool) (coreapi.Outcome, bool) {
	rooter, asks := p.Change.(Rooter)
	if !p.Ask || !asks || !ok && (out.Word != model.Done || !out.Nothing) {
		return out, ok
	}
	// a plan that shows a hidden line, or takes no yes, asks about none
	if _, hidden := p.planBlocks(out.Plan); p.unaskable(hidden) != "" {
		return out, ok
	}
	if _, open := p.unanswered(); open {
		return out, ok
	}
	taken := false
	for _, offer := range rooter.RootOffers() {
		answer, err := h.Ask(ctx, p.masked(offer.Tool)+" takes "+p.masked(offer.Name)+
			" at the root by itself; add the built file there, held by the lock? (y/N) ")
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return coreapi.Outcome{Word: model.Failed, Cause: fmt.Errorf("the answer could not be read: %w", err)}, false
		}
		if yes(answer) {
			rooter.TakeRoot(offer)
			taken = true
		}
	}
	if !taken {
		return out, ok
	}
	return p.Change.Preview(ctx)
}
