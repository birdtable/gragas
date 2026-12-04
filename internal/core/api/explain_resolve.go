package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ChainAsk is what resolve reads besides the rulebook: the releases cache the
// parent is read from, the contract's schemas its bundle is read by, and
// whether a parent the cache does not hold is fetched.
type ChainAsk struct {
	// Cache is the releases cache folder, "" for none.
	Cache string
	// Contracts is the Schema port over the contract's schemas.
	Contracts port.Schema
	// Fetch says the parent is fetched when the cache does not hold it.
	Fetch bool
	// Again is the line that reads the parent again, "" for the caller's.
	Again string
}

// ResolveChain is the effective rulebook of the rulebook at root: a rulebook
// with no parent is the one layer; an overlay reads its parent's bundle at its
// pin through readPinned as a value (A50), fetched into the releases cache
// when ask.Fetch says so, and one that cannot be read is a *ParentError,
// which is ErrNotReady, naming the pin.
func ResolveChain(ctx context.Context, p port.Ports, root model.Root, ask ChainAsk) (model.ResolveReport, error) {
	if err := ctx.Err(); err != nil {
		return model.ResolveReport{}, err
	}
	l, err := rulebookHere(ctx, p, root, false, nil)
	if err != nil {
		return model.ResolveReport{}, err
	}
	book, dir := l.book, l.dir
	var parents []model.ChainLayer
	rel, err := parentBundle(ctx, p, Releases{Cache: ask.Cache, Contracts: ask.Contracts, Fetch: ask.Fetch, Again: ask.Again}, book)
	if err != nil {
		return model.ResolveReport{}, err
	}
	if rel != nil {
		parents = append(parents, parentLayer(book.Identity.Extends.Rulebook, &rel.doc))
	}
	r, err := link.Resolve(book, parents)
	if err != nil {
		return model.ResolveReport{}, err
	}
	return model.ResolveReport{Dir: dir, Resolved: r}, nil
}
