package release

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// divergedFix is how a move made two ways is mended.
const divergedFix = "abort the merge, drop one side's commit that makes its move, merge again, then run the command you want on the merge"

// diverged lists each pair of entries since the merge base, neither on the
// other's chain, that move one field of one entity from the same value to
// different values: one move on each side of a merge, such as one rule
// promoted on one and retired on the other. Both lines are kept and each
// side's plan holds over its own tree, so only the two entries together say
// that the sides disagree. On one branch the later entry's chain reaches the
// earlier one, which is no finding.
func diverged(file string, now Chain, since []HistoryEntry) []model.GateFinding {
	l := linksOf(now)
	order, byEntity := entitiesOf(since)
	var out []model.GateFinding
	for _, entity := range order {
		es := byEntity[entity]
		for i, a := range es {
			for _, b := range es[i+1:] {
				if !movedApart(a, b) || l.reaches(a, b.Digest) || l.reaches(b, a.Digest) {
					continue
				}
				out = append(out, gateFinding(model.GateDiverged, file, b.Line, entity,
					fmt.Sprintf("%s is moved two ways since the merge base, on two branches: the %s entry %d (line %d) makes %s and the %s entry %d (line %d) makes %s, and the history does not say which of the two holds",
						entity, a.Kind, a.Number, a.Line, fieldsChange(*a.Before, a.After), b.Kind, b.Number, b.Line, fieldsChange(*b.Before, b.After)),
					divergedFix))
			}
		}
	}
	return out
}

// entitiesOf groups the entries since the merge base that change an entity
// by the entity, in the order each first comes. An entry with no before
// makes an entity, so it is no change of one.
func entitiesOf(since []HistoryEntry) ([]string, map[string][]HistoryEntry) {
	seen := map[string][]HistoryEntry{}
	var order []string
	for _, e := range since {
		if e.Before == nil {
			continue
		}
		if _, ok := seen[e.Entity]; !ok {
			order = append(order, e.Entity)
		}
		seen[e.Entity] = append(seen[e.Entity], e)
	}
	return order, seen
}

// movedApart says a and b, each a change of one entity, move some field both
// found at one value to two different values. A field only one of them moves
// is no disagreement. Both have a before.
func movedApart(a, b HistoryEntry) bool {
	other := fieldMoves(*b.Before, b.After)
	return slices.ContainsFunc(fieldMoves(*a.Before, a.After), func(m fieldMove) bool {
		return slices.ContainsFunc(other, func(o fieldMove) bool {
			return o.name == m.name && o.was == m.was && m.is != m.was && o.is != o.was && o.is != m.is
		})
	})
}
