package coreapi

// A pinned release's rules, read from its held bundle (the lock's
// file digests hold it, heldToLock) as the book explain and tools read
// them, in place of the release's YAML. It carries what they read: the rules
// with their statements, scope and bindings, the exclusions, the identity's
// urls, parent and tested set, and the structure's parts and kinds. It
// carries no history, terms or proofs: nothing here reads them.

import (
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// bundleBook is the book a release's bundle says: the contract package reads
// it into the model's types, and the bindings are set under their rules here.
// The parent's source is there only when the release carries one.
func bundleBook(doc mc.BundleDocument) model.Book {
	book := contract.BookOf(doc)
	at := map[model.RuleID]int{}
	for i, r := range book.Rules {
		at[r.ID] = i
	}
	attach(book.Rules, at, doc.Bindings)
	return book
}
