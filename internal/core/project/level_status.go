package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// atLevel counts the active rules in force in one of units that a line of
// level, still holding on day, names.
func atLevel(book model.Book, levels []model.PinLevel, day string, units []Scope) int {
	n := 0
	for _, r := range book.Rules {
		named := slices.ContainsFunc(levels, func(k model.PinLevel) bool {
			_, ok := levelNames(k, r)
			return ok && !levelEnded(k, day)
		})
		if (named || r.Level != "") && r.Status == model.Active && slices.ContainsFunc(units, func(s Scope) bool { return Applies(r, s) }) {
			n++
		}
	}
	return n
}
