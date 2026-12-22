package link

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// answering is a loaded store that answers every Select with its rows.
type answering struct {
	port.Rulebook
	rows [][]any
	err  error
}

func (a answering) Select(context.Context, string, ...any) (model.StoreRows, error) {
	return model.StoreRows{Rows: a.rows}, a.err
}

// TestASearchRefusesARowItCannotRead: a row of another shape is an error that
// says so, and never a panic or a search with a word left out.
func TestASearchRefusesARowItCannotRead(t *testing.T) {
	t.Parallel()
	good := []any{"a.rule", int64(3), "one 1 two 2", int64(1), int64(3)}
	if got, err := SearchWords(t.Context(), answering{rows: [][]any{good}}, "one two"); err != nil || len(got) != 1 || got[0].Item != "a.rule" {
		t.Fatalf("SearchWords = %v, %v; want the one rule", got, err)
	}
	for name, row := range map[string][]any{
		"no cells":                {},
		"a cell too few":          good[:4],
		"a length that is text":   {"a.rule", "3", "one 1", int64(1), int64(3)},
		"a word with no count":    {"a.rule", int64(3), "one 1 two", int64(1), int64(3)},
		"a count that is no word": {"a.rule", int64(3), "one two", int64(1), int64(3)},
	} {
		if got, err := SearchWords(t.Context(), answering{rows: [][]any{row}}, "one"); err == nil || !strings.HasPrefix(err.Error(), "link: search the words: ") {
			t.Errorf("%s: SearchWords = %v, %v; want an error of the search", name, got, err)
		}
	}
	gone := errors.New("the store is closed")
	if _, err := SearchWords(t.Context(), answering{err: gone}, "one"); !errors.Is(err, gone) {
		t.Errorf("SearchWords over a store that fails = %v, want its error", err)
	}
}

// TestTheOrderOfARulesWordsChangesNoScore: rules that hold the same words are
// ordered by name, in whatever order the store answers each one's words.
// Risk: a sum of floats in another order differs in its last bit, so one
// rulebook ranks its rules differently from run to run.
func TestTheOrderOfARulesWordsChangesNoScore(t *testing.T) {
	t.Parallel()
	held := []string{"one 1", "two 2", "three 3", "four 1", "five 4", "six 1", "seven 2"}
	var rows [][]any
	for i, item := range []string{"a", "b", "c", "d", "e"} {
		turned := slices.Concat(held[i:], held[:i])
		rows = append(rows, []any{item, int64(14), strings.Join(turned, " "), int64(40), int64(700)})
	}
	for i, word := range held {
		rows = append(rows, []any{"z" + word, int64(500 + i), word, int64(40), int64(700)})
	}
	got, err := SearchWords(t.Context(), answering{rows: rows}, "one two three four five six seven")
	if err != nil || len(got) != 5 {
		t.Fatalf("SearchWords = %v, %v; want five", got, err)
	}
	for i, m := range got {
		if want := string(rune('a' + i)); m.Item != want || m.Score != got[0].Score {
			t.Errorf("place %d is %v; want %s with the score %v", i+1, m, want, got[0].Score)
		}
	}
}
