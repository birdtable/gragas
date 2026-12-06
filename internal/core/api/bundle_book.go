package coreapi

// A pinned release's rules, read from its held bundle (the lock's
// bundle_digest holds it, heldToLock) as the book explain and tools read
// them, in place of the release's YAML. It carries what they read: the rules
// with their statements, scope and bindings, the exclusions, the identity's
// urls, parent and tested set, and the structure's parts and kinds. It
// carries no history, terms or proofs: nothing here reads them.

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// bundleBook is the book a release's bundle says: the contract package reads
// it into the model's types, and the bindings are set under their rules here.
// The parent's source is not in a bundle, so Identity.Extends has none:
// withParentSource gives it.
func bundleBook(doc mc.BundleDocument) model.Book {
	book := contract.BookOf(doc)
	at := map[model.RuleID]int{}
	for i, r := range book.Rules {
		at[r.ID] = i
	}
	attach(book.Rules, at, doc.Bindings)
	return book
}

var errNoParentSource = errors.New("no parent source")

// withParentSource gives the book's parent the source it is fetched from, read
// from the extends of the held copy's own identity file, and only when that
// extends names the same rulebook, version and content hash as the bundle's:
// the copy is held to the lock file by file, and the parent's content hash is
// checked when it is fetched, so a source can only say where to fetch, never
// what is read. A copy whose file names another parent, or none, is refused
// naming the parent the bundle gives. Nothing is taken from the child's pin.
func withParentSource(book *model.Book, held *model.Extends) error {
	e := book.Identity.Extends
	if e == nil {
		return nil
	}
	if held == nil || held.Rulebook != e.Rulebook || held.Version != e.Version || held.ContentHash != e.ContentHash || held.Source == "" {
		return fmt.Errorf("%w: the release's bundle names the parent %s %s (%s), and its rulebook.yaml does not name that parent with a source", errNoParentSource, e.Rulebook, e.Version, e.ContentHash)
	}
	e.Source = held.Source
	return nil
}
