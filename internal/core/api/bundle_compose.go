package coreapi

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// left is why a pinned release was left out of what a book is composed of:
// why in the reader's words, "" for the plain notice, and refused when the
// release does not hold to the recorded fingerprint or its digest list, which
// a fetch does not mend, so the contract checks make it a finding.
type left struct {
	why     string
	refused bool
	// way is wayOut's words for a refusal that no content hash mends, ""
	// for any other.
	way string
	// unfetched says the release was left out only because the releases
	// cache does not hold it, which a fetch mends.
	unfetched bool
}

// composedOf is the parent and the imports of the book as format's contract
// checks read them, each read through readPinned; one that cannot be read is
// left out, with why, which its notice names, and one refused is marked so,
// which makes it a finding. With no releases cache the book is composed of
// nothing, and each pin's notice is the plain one. An error that is no
// pin's to say, a build with no contract schemas, ends the load.
func composedOf(ctx context.Context, p port.Ports, rs Releases, b model.Book) (format.Composed, error) {
	var c format.Composed
	if rs.Cache == "" {
		return c, nil
	}
	if pin, ok := parentPin(b); ok {
		f, out, err := foreignOf(ctx, p, rs, pin)
		if err != nil {
			return c, err
		}
		c.Parent, c.ParentWhy, c.ParentRefused, c.ParentWay = f, out.why, out.refused, out.way
		if out.unfetched {
			c.ParentFetch = FetchParentLine
		}
	}
	for _, pin := range importPins(b) {
		f, out, err := foreignOf(ctx, p, rs, pin)
		if err != nil {
			return c, err
		}
		if f != nil {
			c.Imports = append(c.Imports, *f)
			continue
		}
		if c.ImportWhy == nil {
			c.ImportWhy, c.ImportRefused, c.ImportWay = map[string]string{}, map[string]bool{}, map[string]string{}
		}
		c.ImportWhy[pin.name()] = out.why
		c.ImportWay[pin.name()] = out.way
		c.ImportRefused[pin.name()] = out.refused
	}
	return c, nil
}

// foreignOf is the pinned release as format's contract checks read it: its
// part slugs, its rules' ids and aliases, and its checker code by name,
// publisher and tool. A release not in the cache of a run that fetches
// nothing is left out with no why, so its notice is the plain one; one
// refused is left out marked refused; one that could not be read otherwise
// is left out naming why.
func foreignOf(ctx context.Context, p port.Ports, rs Releases, pin pinned) (*format.Foreign, left, error) {
	r, err := readPinned(ctx, p, rs, pin)
	// A pin with no content hash is a form the identity schema allows, and
	// is refused only where it has to be fetched. A run that fetches nothing
	// leaves it out with the plain notice, which names no fetch, when the
	// cache does not hold its release, as main did; a release the cache
	// holds stays refused, main's finding.
	if pe, ok := errors.AsType[*ParentError](err); ok && pe.unheld && !rs.Fetch {
		if rf, ok := errors.AsType[*release.Refused](err); ok && rf.Cause == release.HashEmpty {
			return nil, left{}, nil
		}
	}
	if pe, ok := errors.AsType[*ParentError](err); ok {
		// A run that fetches nothing, check, says only that the release was
		// not fetched when the cache does not hold it or there is no git to
		// read the cache with: its notice is the one it always gave.
		_, noGit := errors.AsType[*release.NotReady](err)
		if errors.Is(err, port.ErrNotFetched) || (noGit && !rs.Fetch) {
			return nil, left{unfetched: errors.Is(err, port.ErrNotFetched)}, nil
		}
		why := pe.Why
		if why == "" {
			why = pe.Msg
		}
		return nil, left{why: why, refused: RefusedRelease(err), way: wayOut(err, pin, "")}, nil
	}
	if err != nil {
		return nil, left{}, err
	}
	f := &format.Foreign{Rulebook: pin.rulebook, Version: pin.version}
	for _, layer := range r.book.Structure.Layers {
		for _, part := range layer.Parts {
			f.Parts = append(f.Parts, part.Slug)
		}
	}
	// The rules as resolve reads them, status, strength and bindings, which
	// a tightening of one is weighed against, with the aliases the contract
	// checks read.
	f.Rules = parentLayer(pin.rulebook, r.book.Rules).Book.Rules
	for i, rule := range r.book.Rules {
		f.Rules[i].Aliases = append(f.Rules[i].Aliases, rule.Aliases...)
	}
	for _, c := range r.code {
		f.CheckerCode = append(f.CheckerCode, model.CheckerArtifact{Name: string(c.Name), Publisher: string(c.Publisher), Tool: string(c.Tool), Digest: string(c.Digest)})
	}
	return f, left{}, nil
}
