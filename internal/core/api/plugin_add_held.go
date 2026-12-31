package coreapi

// A plugin is added to a rulebook. A project's plugins are those of the rulebook
// it pins, so none is written into a project's folder, where no command reads
// one.

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// addedElsewhere is the refusal of a plugin written into the folder ask.Root,
// where the plugins of that folder are another's: those of the release its
// project pins, or of the folder it pins. next is the way on for a release. It
// is nil where the plugins are the folder's own: a rulebook's, or a folder's of
// no project. A pin or a lock that cannot be read is an error, never a reason to
// write. A reader that knows no pins gives no refusal; the program's own, which
// cmd/gragas hands in, always knows them.
func addedElsewhere(ctx context.Context, p port.Ports, ask model.ChangeAsk, next wayOn) (*model.Refusal, error) {
	b, ok := p.Bundles.(heldReader)
	if !ok {
		return nil, nil
	}
	at, err := b.at(ctx, string(ask.Root))
	if err != nil {
		return nil, unreadNotReady(maskedRefusal(p.Owned, ask.NamesFile, err))
	}
	if !at.pinned && at.of == "" {
		return nil, nil
	}
	say, err := planWords(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, err
	}
	var why string
	if at.pinned {
		why = "this project pins " + releasesSaid(at.books, say) + ", and its plugins are the ones that release ships, read from gragas's own store: a plugin is added to a rulebook, never to a project"
	} else {
		why = fmt.Sprintf("this project pins the rulebook in the folder %s of its repository, and its plugins are the ones that folder holds: a plugin is added there, never to a project", saidFolder(shownFolder(at.of), say))
		next = advise("run the command in the rulebook's folder")
	}
	out, _, err := next.refusal(model.Refused, why)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// addsHeld is the way on of an add refused in a project that pins a release.
func addsHeld() wayOn { return toType("gragas plugin approve --from-lock") }

// stillOwn is addedElsewhere as a plan asks it: a pin that the roll-back of a
// killed run brought back, or that came after the first question, refuses the
// write too.
func stillOwn(ctx context.Context, p port.Ports, ask model.ChangeAsk, next wayOn) error {
	r, err := addedElsewhere(ctx, p, ask, next)
	if r != nil {
		return refusedPlan(*r)
	}
	return err
}

// refusedPlan is r as the error of a plan, which ends the run refused in its
// words.
func refusedPlan(r model.Refusal) error {
	return &apply.RefusedError{Reason: r.Observed(), Hint: r.Hint(), Advice: r.Advice()}
}
