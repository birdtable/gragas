package link

import (
	"cmp"
	"container/heap"
	"math"
	"slices"
)

// WordRow is an item that holds a word a search asks for.
type WordRow struct {
	Item   string
	Length int         // the words of its whole text, a repeated one each time
	Held   []WordCount // the asked words it holds, each once, in one order for every item
}

// WordCount is a word and how often an item's text holds it.
type WordCount struct {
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

// RankWords scores each row by BM25, with bleve's IDF,
// log(1 + (N - n + 0.5) / (n + 0.5)), and returns the five best, highest
// first. items and total are the count of all items and the sum of their
// lengths, those that hold no asked word among them. Equal scores are ordered
// by item, so one table gives one answer.
func RankWords(rows []WordRow, items, total int) []Match {
	holding := map[string]int{}
	for _, r := range rows {
		for _, w := range r.Held {
			holding[w.Word]++
		}
	}
	mean := float64(total) / float64(items)
	best := &matches{}
	for _, r := range rows {
		m := Match{Item: r.Item}
		norm := bm25K1 * (1 - bm25B + bm25B*float64(r.Length)/mean)
		for _, w := range r.Held {
			n, tf := float64(holding[w.Word]), float64(w.Occurrences)
			idf := math.Log(1 + (float64(items)-n+0.5)/(n+0.5))
			m.Score += idf * tf * (bm25K1 + 1) / (tf + norm)
		}
		heap.Push(best, m)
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
