package format

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestLoadTablesReadsTheCheckersAsTheyAreWritten: each row of the table of
// checker code is read whole, a cell it leaves out as none.
func TestLoadTablesReadsTheCheckersAsTheyAreWritten(t *testing.T) {
	t.Parallel()
	got, _, err := loadedTables(t, map[string]string{"checkers.jsonl": "{}\n"}, nil, tablesOf(model.Book{}, "", nil), roomyTotal)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.CheckerRecord{
		{Name: "no-loops", Tool: "lint", Publisher: "@oak", Licence: "MIT"},
		{Name: "short-names", Tool: "lint", Publisher: "elm", From: "base", Licence: "MIT", Digest: "sha256:cc"},
	}
	if !slices.EqualFunc(got.Checkers, want, func(a, b model.CheckerRecord) bool {
		return a.Name == b.Name && a.Tool == b.Tool && a.Publisher == b.Publisher && a.From == b.From && a.Licence == b.Licence && a.Digest == b.Digest
	}) {
		t.Errorf("LoadTables read the checkers %+v, want %+v", got.Checkers, want)
	}
}
