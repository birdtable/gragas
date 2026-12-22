package link

import "github.com/birdtable/gragas/internal/model"

// PageWords is, for each page query with a column that holds one of a closed
// set of words, that set by the column's name, by the query's name: the
// engine's own lists, which the page's types are made from.
func PageWords() map[string]map[string][]string {
	return map[string]map[string][]string{
		"standing": {"standing": words(model.Standings())},
		"marks":    {"mark": words(model.Marks())},
	}
}

// words is a closed set as its strings, in its own order.
func words[T ~string](set []T) []string {
	out := make([]string, len(set))
	for i, w := range set {
		out[i] = string(w)
	}
	return out
}
