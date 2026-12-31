package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAFileBesideTheProjectsFolderIsNotInIt: a row outside the project's folder
// stays, whatever the lines say: website/ beside a project in web is not its
// site/, and neither is site/ at the repository's root. In a project at the
// root every row is in it.
// Risk: a line for a folder of the project drops findings of a file outside it.
func TestAFileBesideTheProjectsFolderIsNotInIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		folder     string
		rows, left []string
	}{
		"a project in a folder": {"web", []string{"web/site/a.go", "website/b.go", "site/c.go"}, []string{"website/b.go", "site/c.go"}},
		"a project at the root": {"", []string{"site/a.go", "website/b.go"}, []string{"website/b.go"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var r reportRead
			for _, path := range c.rows {
				r.found = append(r.found, model.BaselineRow{Path: path, Rule: "r"})
			}
			in := projectBooked{day: "2026-12-31", book: model.Book{Rules: []model.Rule{{ID: "r"}}},
				levels: []model.PinLevel{{For: "all", Is: model.LoudReport, In: []string{"site"}}}}
			r.dropQuiet(in, c.folder)
			var left []string
			for _, row := range r.found {
				left = append(left, row.Path)
			}
			if !slices.Equal(left, c.left) {
				t.Errorf("left %q, want %q", left, c.left)
			}
		})
	}
}
