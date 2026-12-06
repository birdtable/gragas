package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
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
	if l.Pin.Version == "" {
		rep, err := pinnedBook(ctx, p, l, ask.NamesFile)
		return rep.Book, err
	}
	// The copy is read through readPinned, the one path: held to the content
	// hash of the pin AtLock gave it, and to its digest list. The cache alone
	// is read, nothing is fetched.
	rs := ask.Releases
	rs.Fetch = false
	pin := pinned{role: "release", rulebook: l.Pin.Rulebook, version: l.Pin.Version, source: l.Pin.Source, hash: l.Pin.ContentHash,
		field: l.PinPath + ": content_hash"}
	got, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		if errors.Is(err, ErrNotReady) {
			return model.Book{}, err
		}
		return model.Book{}, fmt.Errorf("%w: the release %s of %s: %w", ErrNotReady, l.Pin.Version, l.Pin.Rulebook, err)
	}
	book := bundleBook(got.doc)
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
	// The bundle holds a release's own rules, not the records an overlay or
	// an importer keeps of a rule it borrows, from its parent or an import, so
	// the copy's own are read from it: each is a file of the copy's digest
	// list, held like the bundle.
	if book.Identity.Extends != nil || slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return r.Origin == model.Imported }) {
		// A copy with no rulebook.yaml holds no records to read: a book with a
		// parent is refused above, for it names its source there.
		if book.BindingRecords, err = format.RecordsOf(p.Tree, l.Rulebook); err != nil && !errors.Is(err, format.ErrNoBook) {
			return model.Book{}, fmt.Errorf("%w: the release %s of %s holds no readable binding records: %w", ErrNotReady, l.Pin.Version, l.Pin.Rulebook, err)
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
