package link_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
)

// TestAWordIsScoredByBM25WithBleveIDF: the scores of a three-item table are the
// numbers worked by hand from BM25 with bleve's IDF, k1 1.2 and b 0.75, so the
// shorter item that holds the word once ranks above the longer one that holds
// it twice. Risk: the IDF, a constant or the length weight drifts, and search
// orders items by another measure than the one platform ruled.
func TestAWordIsScoredByBM25WithBleveIDF(t *testing.T) {
	t.Parallel()
	rows := []link.WordRow{held("a", 3, "go", 2), held("b", 1, "go", 1)}
	// N 3, mean length 5/3, n 2: idf ln(1.6). a: tf 2, length 3; b: tf 1, length 1.
	want := []link.Match{{Item: "b", Score: 0.5619609}, {Item: "a", Score: 0.5275551}}
	got := link.RankWords(rows, 3, 5)
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i].Item != want[i].Item || math.Abs(got[i].Score-want[i].Score) > 1e-6 {
			t.Errorf("match %d is %v, want %v", i, got[i], want[i])
		}
	}
}

// TestOnlyTheFiveBestAreReturnedHighestFirst: of eight items that each hold the
// word a different number of times, the five that hold it most come back, in
// order. Risk: the heap keeps the weakest instead of the best, or returns more
// than five.
func TestOnlyTheFiveBestAreReturnedHighestFirst(t *testing.T) {
	t.Parallel()
	var rows []link.WordRow
	for i := 1; i <= 8; i++ {
		rows = append(rows, held(fmt.Sprintf("item%d", i), 9, "rule", i))
	}
	got := items(link.RankWords(rows, 9, 81))
	if want := []string{"item8", "item7", "item6", "item5", "item4"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestEqualScoresAreOrderedByItem: items of one shape score the same, so the
// answer is ordered by item. Risk: the order the store answered its rows in
// leaks into the answer.
func TestEqualScoresAreOrderedByItem(t *testing.T) {
	t.Parallel()
	var rows []link.WordRow
	for _, item := range []string{"f", "b", "e", "a", "d", "c", "g"} {
		rows = append(rows, held(item, 1, "same", 1))
	}
	if got, want := items(link.RankWords(rows, 8, 8)), []string{"a", "b", "c", "d", "e"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestNoRowIsNoMatch: a search no item answers is an empty answer. Risk: a
// table of no items divides by zero.
func TestNoRowIsNoMatch(t *testing.T) {
	t.Parallel()
	if got := link.RankWords(nil, 0, 0); len(got) != 0 {
		t.Errorf("no row gave %v", got)
	}
}

// held is an item of length words that holds word n times.
func held(item string, length int, word string, n int) link.WordRow {
	return link.WordRow{Item: item, Length: length, Held: []link.WordCount{{Word: word, Occurrences: n}}}
}

func items(ms []link.Match) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Item)
	}
	return out
}
