package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bookAtLock is the book explain and tools read for l: a release pin's from
// its held bundle (bundleBook), a folder pin's from the folder's files, as
// pinnedBook reads it. The release copy was held before it was opened (the
// pin's content hash, or the lock's digest through AtLock), so its bundle is
// read as the copy has it. A bundle that cannot judge the project is
// ErrNotReady, as for a folder book (bookReady).
func bookAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.Book, error) {
	if l.Pin.Version == "" || l.Pin.Version != "" {
		rep, err := pinnedBook(ctx, p, l, ask.NamesFile)
		return rep.Book, err
	}
	data, err := p.Tree.ReadSoleWithin(l.Rulebook, BundlePath, release.MaxFile)
	if err != nil {
		return model.Book{}, fmt.Errorf("%w: the release %s of %s holds no readable %s: %w", ErrNotReady, l.Pin.Version, l.Pin.Rulebook, BundlePath, err)
	}
	if ask.Releases.Contracts == nil {
		return model.Book{}, errors.New("this build reads no contract document, so the bundle of the pinned release cannot be read")
	}
	doc, err := contract.ReadBundle(data, contract.Schemas{Check: ask.Releases.Contracts, Files: p.Assets})
	if err != nil {
		return model.Book{}, fmt.Errorf("%w: the bundle of the release %s of %s: %w", ErrNotReady, l.Pin.Version, l.Pin.Rulebook, err)
	}
	book := bundleBook(doc)
	if book.Identity.Extends != nil {
		held, err := format.ExtendsOf(p.Tree, p.Schema, l.Rulebook)
		if err != nil {
			e := book.Identity.Extends
			return model.Book{}, fmt.Errorf("%w: the release %s of %s names the parent %s %s, and the copy's own extends cannot be read: %w", ErrNotReady, l.Pin.Version, l.Pin.Rulebook, e.Rulebook, e.Version, err)
		}
		if err := withParentSource(&book, held); err != nil {
			return model.Book{}, fmt.Errorf("%w: %w", ErrNotReady, err)
		}
	}
	return book, bundleReady(book, l)
}

// bundleReady is bookReady for a book read from a bundle: a release was
// checked when it was made, so its findings are not read again here, and the
// rest stands: it holds a rule and the parts, the kinds and the globs the pin
// and the rules name.
func bundleReady(b model.Book, l project.Loaded) error {
	if len(b.Rules) == 0 {
		return fmt.Errorf("%w: the release the pin names holds no rule", ErrNotReady)
	}
	if lacking := partsLacking(b, l.Pin.Parts); len(lacking) > 0 {
		return fmt.Errorf("%w: %s names %s, which the release does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if lacking := kindsLacking(b, l.Pin.Kinds); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the kind %s, which the release's structure does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if rule, why := globsUnread(b, l.Pin.Parts); why != nil {
		return fmt.Errorf("%w: rule %s gives a path gragas cannot read: %w", ErrNotReady, rule, why)
	}
	return nil
}
