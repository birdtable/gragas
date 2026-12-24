package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReleasePinsBookIsReadFromItsBundleAlone: a project pinned to a release
// is explained from the release's rulebook.json, which here carries a bundle
// document for the stand-in store: the copy holds no rule file, and the book
// has the document's rules.
// Risk: a release pin still read from rule files, which the lock's digest list
// holds only as a list the release's author could rewrite whole.
func TestAReleasePinsBookIsReadFromItsBundleAlone(t *testing.T) {
	t.Parallel()
	// No parent and no imported rule: the copy holds no record to read, and
	// none is asked of it.
	w, l, ask := releasePin(t, func(d *model.Book) {
		d.Identity.Extends = nil
		for i := range d.Rules {
			if d.Rules[i].Origin == model.Imported {
				d.Rules[i].Origin = model.Authored
			}
		}
	}, nil)
	doc := releasedBook(t)
	book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
	if err != nil {
		t.Fatalf("BookAtLock = %v, want the bundle's book", err)
	}
	if len(book.Rules) != len(doc.Rules) || len(book.Rules) == 0 {
		t.Errorf("the book holds %d rules; want the bundle's %d", len(book.Rules), len(doc.Rules))
	}
}

// TestAReleasePinsBookKeepsAnImportedRule: a release that
// imports a rule keeps the rule's origin.
// Risk: a bundle read that drops the origin.
func TestAReleasePinsBookKeepsAnImportedRule(t *testing.T) {
	t.Parallel()
	w, l, ask := releasePin(t, func(d *model.Book) {
		d.Identity.Extends = nil
		d.Rules[0].Origin = model.Imported
	}, map[string]string{"rulebook.yaml": overlayIdentity("t2:" + strings.Repeat("b", 64))})
	book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
	if err != nil {
		t.Fatalf("BookAtLock = %v, want the bundle's book", err)
	}
	if book.Rules[0].Origin != model.Imported {
		t.Errorf("origin = %q, want imported", book.Rules[0].Origin)
	}
}
