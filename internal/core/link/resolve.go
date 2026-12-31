package link

import (
	"github.com/birdtable/gragas/internal/model"
)

// Resolve is the rulebook's entries, each with the layer it is set by (S8): the
// book's own name, since a release over a base holds the combined rules. It
// reads no file, calls no port and fetches nothing.
func Resolve(book model.Book) model.Resolved {
	out := model.Resolved{Layers: []string{book.Identity.Name}, Entries: []model.ResolvedEntry{}}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			out.Entries = append(out.Entries, model.ResolvedEntry{Rule: r.ID, Binding: b, Layer: book.Identity.Name, How: model.ResolvedSet})
		}
	}
	return out
}
