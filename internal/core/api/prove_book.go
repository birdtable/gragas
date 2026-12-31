package coreapi

import (
	"context"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// proveBook reads the rulebook under root, refusing a root with none and a
// book with findings, and sets out.File to the grid's path. It hands back the
// whole report, whose sites place the proof findings at their rules' lines. The pairs are read
// in the rulebook's own folder, opened as a root of its own, which it returns;
// the grid is read and written by the root and its path there, and the lock
// and the journal are the root's, as for every other write of the rulebook's.
func proveBook(ctx context.Context, p port.Ports, root model.Root, say proof.Say, out *Proved) (BookReport, model.Root, error) {
	in, err := readBook(ctx, p, root, say)
	if err != nil {
		return BookReport{}, "", err
	}
	if !in.hasBook {
		return BookReport{}, "", ErrNoBook
	}
	if n := len(in.rep.Findings); n > 0 {
		return BookReport{}, "", &FindingsError{Count: n}
	}
	if err := heldToBase(in.rep.Book.Identity); err != nil {
		return BookReport{}, "", err
	}
	out.File = path.Join(in.rep.Dir, proof.Path)
	dir, err := p.Tree.OpenIn(root, in.rep.Dir)
	if err != nil {
		return BookReport{}, "", fmt.Errorf("the rulebook's folder could not be opened: %w", err)
	}
	return in.rep, dir, nil
}
