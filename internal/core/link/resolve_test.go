package link_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

func bnd(key string, v any) model.Binding {
	return model.Binding{Tool: "t", Target: "config", Key: key, Value: v, Rung: 1}
}

func layer(name string, rules ...model.Rule) model.ChainLayer {
	return model.ChainLayer{Name: name, Book: model.Book{Identity: model.RulebookIdentity{Name: name}, Rules: rules}}
}

// TestResolveListsEveryBindingAsTheBooksOwn: one entry for each binding, in the
// rules' order, set by the book. Risk: a binding the report leaves out.
func TestResolveListsEveryBindingAsTheBooksOwn(t *testing.T) {
	t.Parallel()
	book := layer("solo",
		model.Rule{ID: "a.b.1", Bindings: []model.Binding{bnd("k1", 1), bnd("k2", 1)}},
		model.Rule{ID: "a.b.2", Bindings: []model.Binding{bnd("k3", 1)}}).Book
	got := link.Resolve(book)
	var rows []string
	for _, e := range got.Entries {
		rows = append(rows, string(e.Rule)+" "+e.Binding.Key+" "+e.Layer+" "+string(e.How))
	}
	want := []string{"a.b.1 k1 solo set", "a.b.1 k2 solo set", "a.b.2 k3 solo set"}
	if !slices.Equal(rows, want) || !slices.Equal(got.Layers, []string{"solo"}) {
		t.Errorf("rows %v, layers %v", rows, got.Layers)
	}
}
