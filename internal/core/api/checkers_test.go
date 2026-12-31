package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// checkersWorld is a rulebook below the folder book/ with the files given
// beside its identity, structure and rules.
func checkersTables(t *testing.T, edit func(*model.Book), files map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := tableWorld(t)
	all := tableBook("book/")
	if edit != nil {
		all = tableBook("book/", edit)
	}
	// checker code stands at the repository's root; a table lies with the book
	for k, v := range files {
		if !strings.HasPrefix(k, "checkers/") && !strings.HasPrefix(k, "book/") {
			k = "book/" + k
		}
		all[k] = v
	}
	return w, w.Seed("repo", all)
}

// declared is the checkers table with one checker a row.
func declared(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
