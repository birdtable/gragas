package porttest_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAHeldBookKeepsItsSigns: a book's signs come back as rows, so what reads
// the held book sees them.
// Planted failure: the rows of the signs are not written.
func TestAHeldBookKeepsItsSigns(t *testing.T) {
	t.Parallel()
	book := model.Book{Signs: []model.Sign{{Dimension: "kind", Tag: "cli", Pattern: "main.go"}, {Dimension: "part", Tag: "web", Dependency: "react"}}}
	got := porttest.BookRows(map[string]string{"signs": "signs"}, book)["signs"].Rows
	want := [][]any{{"kind", "kind.cli", "main.go", ""}, {"part", "web", "", "react"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the rows of the signs are %v, want %v", got, want)
	}
}
