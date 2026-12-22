package coreapi

// The rulebook a project's pin names, as a check reads it.

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// pinnedBook reads the rulebook the pin of l names, once no run is left open
// in it (refuseOpenRun). A book that cannot judge the project (bookReady) is
// ErrNotReady: nothing can be said against it. A pinned release's files are
// read as Load walked them (heldTree), and one that is not is refused.
func pinnedBook(ctx context.Context, p port.Ports, l project.Loaded, namesFile string) (BookReport, error) {
	if err := refuseOpenRun(ctx, p, l.Rulebook); err != nil {
		return BookReport{}, err
	}
	read, refused := heldRulebook(p, l)
	rep, err := LoadBookNamed(ctx, read, l.Rulebook, namesFile)
	if r := refused(); r != nil {
		return BookReport{}, r
	}
	if err != nil {
		return BookReport{}, err
	}
	if err := bookReady(rep, l); err != nil {
		return BookReport{}, err
	}
	return rep, nil
}
