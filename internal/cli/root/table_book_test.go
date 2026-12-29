package root

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// statedBook is a small base book of one rule, as its tables state it.
func statedBook() model.Book {
	return model.Book{
		Identity: model.RulebookIdentity{Name: "example", Version: "1.0.0", Licences: model.Licences{Rules: "CC-BY-4.0"}, Owners: []string{"team-a"},
			Governance: model.Governance{Contribution: model.ContributionOpen, TrialReleases: 1, ReviewDays: 30}},
		Structure: model.Structure{Layers: []model.Layer{{Slug: "language", Name: "Language", Parts: []model.Part{{Slug: "go", Name: "Go",
			Concerns: []model.Concern{{Slug: "errors", Name: "Errors"}}}}}}},
		Rules: []model.Rule{{ID: "go.errors.1", Statement: "Wrap an error.", Strength: model.Must, Status: model.Proposed, Origin: model.Authored}},
	}
}

// bookTables is book under dir ("" or ending in a slash), as its table files.
func bookTables(dir string, book model.Book) map[string]string {
	out := map[string]string{}
	for name, text := range porttest.BookFiles(book) {
		out[dir+name] = text
	}
	return out
}

// provedFiles is, under dir, statedBook with its rule in force, from a source,
// with one pair and a binding of it for each tool, each with more after its run
// point. The rule's line is as gragas writes it.
func provedFiles(dir, more string, tools ...string) map[string]string {
	book := statedBook()
	book.Sources = []model.Source{{Slug: "effective-go", Kind: "guide", Title: "Effective Go", Locator: "https://go.dev/doc/effective_go"}}
	var bindings []string
	for _, tool := range tools {
		book.Rules[0].Bindings = append(book.Rules[0].Bindings, model.Binding{Tool: tool})
		bindings = append(bindings, `{"tool":"`+tool+`","target":"source","entry":"wrap-errors","value":true,"severity":"error","rung":1,"run_point":"commit"`+more+`}`)
	}
	out := bookTables(dir, book)
	out[dir+"language/go/rules/errors.jsonl"] = `{"id":"go.errors.1","statement":"Wrap an error.","strength":"must","status":"active","origin":"authored","tags":["go","go.errors"],` +
		`"sources":[{"ref":"effective-go","backs":"statement"}],"pairs":[{"number":1,"target":"source"}],"bindings":[` + strings.Join(bindings, ",") + "]}\n"
	return out
}
