package coreapi_test

import "github.com/birdtable/gragas/internal/model"

// followGates adds an organisation's gates part to the book of projectOf, so
// that a pin that follows it loads: a finding of a rule of gates is listed for
// such a pin alone.
func followGates(w projWorld, rules []model.Rule) {
	w.Seed("book", projBook(rules, func(b *model.Book) {
		b.Structure.Layers = append(b.Structure.Layers, model.Layer{Slug: "org", Name: "Organisation", Parts: []model.Part{
			{Slug: "gates", Name: "Gates", Concerns: []model.Concern{{Slug: "hooks", Name: "Hooks"}}},
		}})
	}))
}
