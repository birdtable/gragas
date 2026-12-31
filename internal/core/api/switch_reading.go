package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// readSides gives move what check reads the project by before the switch and
// after it (S28), so that its plan names each check that is lost. The reading's
// pin is already the one the yes leaves.
func (w switchWrite) readSides(ctx context.Context, got upgradeGot, move *project.SwitchInput) {
	was := w.left
	if w.r.several != nil {
		was = w.r.several.whole
		move.Before = got.from.book().Rules
	}
	move.Folder, move.OwnRules = was.Folder, w.own
	// each side's take is looked up in its book as its own pairs have it
	move.Was, was.Packages = w.switchReading(ctx, was, got.from.paired(move.Pinned).book())
	move.Is, _ = w.switchReading(ctx, w.r.l, got.to.paired(w.moves.Pairs).book())
	move.Levels = was.Levels()
}

// switchReading is what check reads l by with book, and the pins of its
// packages.
func (w switchWrite) switchReading(ctx context.Context, l project.Loaded, book model.Book) (project.SwitchReading, []project.PackagePin) {
	units, pins, err := readUnits(ctx, w.r.p, l, w.r.ask, book)
	out := project.ReadingOf(l, pins, book.Rules)
	if err != nil || len(units) == 0 {
		out.Units = []project.SwitchUnit{{Dir: l.Folder, Scope: project.DeclaredScope(book, l.Pin.Tags)}}
		return out, pins
	}
	for _, u := range units {
		out.Units = append(out.Units, project.SwitchUnit{Dir: u.dir, Scope: u.scope})
	}
	return out, pins
}
