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
	rows := []link.WordRow{
		{Item: "a", Word: "go", Occurrences: 2}, {Item: "a", Word: "test", Occurrences: 1},
		{Item: "b", Word: "go", Occurrences: 1},
		{Item: "c", Word: "rust", Occurrences: 1},
	}
	// N 3, mean length 5/3, n 2: idf ln(1.6). a: tf 2, length 3; b: tf 1, length 1.
	want := []link.Match{{Item: "b", Score: 0.5619609}, {Item: "a", Score: 0.5275551}}
	got := link.RankWords(rows, []string{"go"})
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
// order, and an item that holds no asked word is no match. Risk: the heap keeps
// the weakest instead of the best, or returns more than five.
func TestOnlyTheFiveBestAreReturnedHighestFirst(t *testing.T) {
	t.Parallel()
	var rows []link.WordRow
	for i := 1; i <= 8; i++ {
		item := fmt.Sprintf("item%d", i)
		rows = append(rows, link.WordRow{Item: item, Word: "rule", Occurrences: i}, link.WordRow{Item: item, Word: "pad", Occurrences: 9 - i})
	}
	rows = append(rows, link.WordRow{Item: "other", Word: "pad", Occurrences: 9})
	got := items(link.RankWords(rows, []string{"rule"}))
	if want := []string{"item8", "item7", "item6", "item5", "item4"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestEqualScoresAreOrderedByItemAndAWordAskedTwiceCountsOnce: items of one
// shape score the same, so the answer is ordered by item; asking a word twice
// gives the scores of asking it once. Risk: a map's order leaks into the answer,
// or a repeated word doubles a score.
func TestEqualScoresAreOrderedByItemAndAWordAskedTwiceCountsOnce(t *testing.T) {
	t.Parallel()
	var rows []link.WordRow
	for _, item := range []string{"f", "b", "e", "a", "d", "c", "g"} {
		rows = append(rows, link.WordRow{Item: item, Word: "same", Occurrences: 1})
	}
	rows = append(rows, link.WordRow{Item: "h", Word: "else", Occurrences: 1})
	once := link.RankWords(rows, []string{"same"})
	if want := []string{"a", "b", "c", "d", "e"}; !slices.Equal(items(once), want) {
		t.Errorf("got %v, want %v", items(once), want)
	}
	if twice := link.RankWords(rows, []string{"same", "same"}); !slices.Equal(twice, once) {
		t.Errorf("asking twice gave %v, asking once %v", twice, once)
	}
}

// TestAnEmptyTableOrNoMatchingWordIsNoMatch: no rows, or no row that holds an
// asked word, is an empty answer. Risk: an empty table divides by zero.
func TestAnEmptyTableOrNoMatchingWordIsNoMatch(t *testing.T) {
	t.Parallel()
	if got := link.RankWords(nil, []string{"go"}); len(got) != 0 {
		t.Errorf("an empty table gave %v", got)
	}
	if got := link.RankWords([]link.WordRow{{Item: "a", Word: "go", Occurrences: 1}}, []string{"rust"}); len(got) != 0 {
		t.Errorf("no matching word gave %v", got)
	}
}

func items(ms []link.Match) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Item)
	}
	return out
}
