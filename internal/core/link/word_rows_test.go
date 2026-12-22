package link

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// answering is a loaded store that answers every Select with one row.
type answering struct {
	port.Rulebook
	row []any
	err error
}

func (a answering) Select(context.Context, string, ...any) (model.StoreRows, error) {
	return model.StoreRows{Rows: [][]any{a.row}}, a.err
}

// TestASearchRefusesARowItCannotRead: a row of another shape is an error that
// says so, and never a panic or a search with a word left out.
func TestASearchRefusesARowItCannotRead(t *testing.T) {
	t.Parallel()
	good := []any{"a.rule", int64(3), "one 1 two 2", int64(1), int64(3)}
	if got, err := SearchWords(t.Context(), answering{row: good}, "one two"); err != nil || len(got) != 1 || got[0].Item != "a.rule" {
		t.Fatalf("SearchWords = %v, %v; want the one rule", got, err)
	}
	for name, row := range map[string][]any{
		"no cells":                {},
		"a cell too few":          good[:4],
		"a length that is text":   {"a.rule", "3", "one 1", int64(1), int64(3)},
		"a word with no count":    {"a.rule", int64(3), "one 1 two", int64(1), int64(3)},
		"a count that is no word": {"a.rule", int64(3), "one two", int64(1), int64(3)},
	} {
		if got, err := SearchWords(t.Context(), answering{row: row}, "one"); err == nil || !strings.HasPrefix(err.Error(), "link: search the words: ") {
			t.Errorf("%s: SearchWords = %v, %v; want an error of the search", name, got, err)
		}
	}
	gone := errors.New("the store is closed")
	if _, err := SearchWords(t.Context(), answering{err: gone}, "one"); !errors.Is(err, gone) {
		t.Errorf("SearchWords over a store that fails = %v, want its error", err)
	}
}
