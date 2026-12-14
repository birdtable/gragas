package link

import (
	"cmp"
	"container/heap"
	"math"
	"slices"
)

// WordRow is one row of the copy's word table (contract.CopyTables): a word of
// an item's text and how often the item holds it.
type WordRow struct {
	Item        string
	Word        string
	Occurrences int
}

// Match is an item a word search found, with its BM25 score.
type Match struct {
	Item  string
	Score float64
}

// The BM25 constants of platform's ruling: k1 saturates a word repeated in one
// item, and b weighs an item's length against the mean.
const (
	bm25K1  = 1.2
	bm25B   = 0.75
	topMany = 5
)

// RankWords scores each item of rows against words by BM25, with bleve's IDF,
// log(1 + (N - n + 0.5) / (n + 0.5)), and returns the five best, highest
// first. Equal scores are ordered by item, so one table gives one answer. A
// word given twice counts once, and an item that holds none of words is no
// match.
func RankWords(rows []WordRow, words []string) []Match {
	length := map[string]int{}
	holding := map[string]int{}
	asked := map[string]bool{}
	for _, w := range words {
		asked[w] = true
	}
	total := 0
	for _, r := range rows {
		length[r.Item] += r.Occurrences
		total += r.Occurrences
		if asked[r.Word] {
			holding[r.Word]++
		}
	}
	if len(length) == 0 {
		return nil
	}
	items, mean := float64(len(length)), float64(total)/float64(len(length))
	score := map[string]float64{}
	for _, r := range rows {
		if !asked[r.Word] {
			continue
		}
		n, tf := float64(holding[r.Word]), float64(r.Occurrences)
		idf := math.Log(1 + (items-n+0.5)/(n+0.5))
		norm := bm25K1 * (1 - bm25B + bm25B*float64(length[r.Item])/mean)
		score[r.Item] += idf * tf * (bm25K1 + 1) / (tf + norm)
	}
	best := &matches{}
	for item, s := range score {
		heap.Push(best, Match{Item: item, Score: s})
		if best.Len() > topMany {
			heap.Pop(best)
		}
	}
	out := slices.Clone(*best)
	slices.SortFunc(out, func(a, b Match) int { return better(b, a) })
	return out
}

// better orders a before b when a ranks lower: a lower score, or at one score
// the later item.
func better(a, b Match) int {
	if c := cmp.Compare(a.Score, b.Score); c != 0 {
		return c
	}
	return cmp.Compare(b.Item, a.Item)
}

// matches is a min-heap of the best matches so far: its root is the weakest,
// the one a better match pushes out.
type matches []Match

func (m matches) Len() int           { return len(m) }
func (m matches) Less(i, j int) bool { return better(m[i], m[j]) < 0 }
func (m matches) Swap(i, j int)      { m[i], m[j] = m[j], m[i] }
func (m *matches) Push(x any) {
	if match, ok := x.(Match); ok {
		*m = append(*m, match)
	}
}

func (m *matches) Pop() any {
	old := *m
	last := old[len(old)-1]
	*m = old[:len(old)-1]
	return last
}
