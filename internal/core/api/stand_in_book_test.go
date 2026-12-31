package coreapi_test

// A stand-in release says its book as the model holds it: no store runs here
// to load rule files, so a test hands the book whole.

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

const (
	// parentBook is the book of the parent stand-in.
	parentBook = "testdata/parent/book.json"
	// fixtureBookFile is the book of the fixture release.
	fixtureBookFile = "testdata/fixture_book.json"
)

// bookIn is the book a release's rulebook.json holds, and false for any other
// file.
func bookIn(data []byte) (model.Book, bool) {
	var file struct{ Book *model.Book }
	if json.Unmarshal(data, &file) != nil || file.Book == nil {
		return model.Book{}, false
	}
	wholeValues(file.Book.Rules)
	ruleTags(data, file.Book.Rules)
	return *file.Book, true
}

// ruleTags gives each rule the tags its JSON names, which a real load takes
// from the tables: model.Rule writes none.
func ruleTags(data []byte, rules []model.Rule) {
	var file struct {
		Book struct {
			Rules []struct{ Tags []model.RuleTag }
		}
	}
	if json.Unmarshal(data, &file) != nil || len(file.Book.Rules) != len(rules) {
		return
	}
	for i, r := range file.Book.Rules {
		rules[i].Tags = r.Tags
	}
}

// releasedBook is the book of the fixture release.
func releasedBook(t *testing.T) model.Book {
	t.Helper()
	data, err := os.ReadFile(fixtureBookFile)
	if err != nil {
		t.Fatal(err)
	}
	var book model.Book
	if err := json.Unmarshal(data, &book); err != nil {
		t.Fatal(err)
	}
	wholeValues(book.Rules)
	return book
}

// wholeValues gives a binding's whole numbers the type a load gives them,
// which JSON does not keep.
func wholeValues(rules []model.Rule) {
	for i := range rules {
		for k := range rules[i].Bindings {
			b := &rules[i].Bindings[k]
			b.Value, b.Fills = whole(b.Value), whole(b.Fills)
			for name, v := range b.Options {
				b.Options[name] = whole(v)
			}
		}
	}
}

func whole(v any) any {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) {
			return int64(x)
		}
	case []any:
		for i := range x {
			x[i] = whole(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = whole(x[k])
		}
	}
	return v
}
