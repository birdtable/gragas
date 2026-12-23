package coreapi

import (
	"context"
	"fmt"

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
	// Say is as in Releases.
	Say func(word string) string
}

// ResolveChain is the effective rulebook of the rulebook at root: a rulebook
// with no parent is the one layer; an overlay reads its parent's bundle at its
// pin through readPinned as a value (A50), fetched into the releases cache
// when ask.Fetch says so, and one that cannot be read is a *ParentError,
// which is ErrNotReady, naming the pin. A chain is two layers at most: a
// parent that pins a parent of its own is a *ParentError too (pastTwoLayers).
func ResolveChain(ctx context.Context, p port.Ports, root model.Root, ask ChainAsk) (model.ResolveReport, error) {
	if err := ctx.Err(); err != nil {
		return model.ResolveReport{}, err
	}
	l, err := rulebookHere(ctx, p, root, false, nil, nil)
	if err != nil {
		return model.ResolveReport{}, err
	}
	book, dir := l.book, l.dir
	var parents []model.ChainLayer
	rel, err := parentBundle(ctx, p, Releases(ask), book)
	if err != nil {
		return model.ResolveReport{}, err
	}
	if rel != nil {
		if err := pastTwoLayers(rel); err != nil {
			return model.ResolveReport{}, err
		}
		parents = append(parents, parentLayer(book.Identity.Extends.Rulebook, rel.book.Rules))
	}
	r, err := link.Resolve(book, parents)
	if err != nil {
		return model.ResolveReport{}, fmt.Errorf("resolve the book through its parents: %w", err)
	}
	return model.ResolveReport{Dir: dir, Resolved: r}, nil
}

// pastTwoLayers is the *ParentError of a parent whose bundle pins a parent of
// its own, nil for one that pins none. The grandparent is read from nowhere,
// so its rules would be missing from the chain, and resolving the two layers
// alone would list an effective rulebook that is not the chain's. The
// parent's own pin is not read to decide anything else: only that one is
// there, which ends the run, so it can only narrow what resolves. The
// grandparent is named for the person, as its bundle gives it.
func pastTwoLayers(rel *pinnedRelease) *ParentError {
	gp := rel.book.Identity.Extends
	if gp == nil {
		return nil
	}
	why := fmt.Sprintf("a chain past two layers is not resolved yet: the %s %s extends %s %s, and this engine reads the %s alone",
		rel.pin.role, rel.pin.name(), gp.Rulebook, gp.Version, rel.pin.role)
	return &ParentError{Msg: why, Why: why}
}
