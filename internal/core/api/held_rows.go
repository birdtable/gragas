package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ViewStanding is the standing and the marks of every rule of book, read from the
// rule_standing view over grid and chain (link.StandingAsks). files are those
// book was loaded from, where it is kept in tables: the store answers the load
// it already holds. Nil loads an empty rulebook, which the query reads nothing
// of.
func ViewStanding(ctx context.Context, p port.Ports, files []model.StoreFile, book model.Book, grid model.Grid, chain model.Chain) (held []model.Held, err error) {
	asks, err := link.StandingAsks(book.Rules, grid, chain)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	var rb port.Rulebook
	if files == nil {
		rb, err = p.Store.Load(ctx, loadedTables(), nil, nil, []model.StoreFile{})
	} else {
		// the files are a book's that has loaded, so its keys have been judged
		rb, err = loadOwnTables(ctx, p.Store, files)
	}
	if err != nil {
		return nil, fmt.Errorf("load the rulebook for its standing: %w", err)
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	held, err = link.HeldStanding(ctx, rb, asks)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return held, nil
}
