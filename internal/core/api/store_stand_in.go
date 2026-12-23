package coreapi

// What a stand-in store is handed by a test whose package may not import the
// core: the load's queries, and the book a bundle document says.

import (
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// LoadQueries are the SELECTs a load of a rulebook's tables asks.
func LoadQueries() map[string]string { return format.LoadQueries() }

// DocumentBook is the book the bundle document data says, and false where data
// is none.
func DocumentBook(data []byte) (model.Book, bool) {
	var doc mc.BundleDocument
	v, err := canon.Decode(data)
	if err != nil || doc.FromCanon(v) != nil {
		return model.Book{}, false
	}
	book := bundleBook(doc)
	// a table holds a parent's source as it is written
	if e := book.Identity.Extends; e != nil {
		e.Source = string(doc.Identity.Extends.Source)
	}
	return book, true
}
