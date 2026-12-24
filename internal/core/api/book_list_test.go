package coreapi_test

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoTableGragasWorksOutIsReadFromARulebooksFolder: each table of standing
// gragas makes, and any added later, is refused by name where a rulebook's
// folder holds it.
// Risk: a new such table is taken from a folder, and its rows are read as
// gragas's own.
func TestNoTableGragasWorksOutIsReadFromARulebooksFolder(t *testing.T) {
	t.Parallel()
	for table, name := range contract.StandingTableFiles() {
		w := porttest.NewWorld(t)
		root := w.Seed("book", map[string]string{"rulebook.json": "{}\n", name: "{}\n"})
		_, err := format.StoreFiles(w.Ports().Tree, root, "", contract.MaxDocument)
		if !errors.Is(err, format.ErrBadTables) {
			t.Errorf("%s in a folder: %v, want it refused", table, err)
		}
	}
}
