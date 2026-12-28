package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// suppressedRules counts, by rule, what the comments and ignore files of the
// head silence, the old and the new, and how many of those no waiver clears.
// The list is empty, and not nil, where they silence nothing.
func suppressedRules(s suppressions, lines *ignoreLines) []model.SuppressedRule {
	counts := map[model.RuleID]model.SuppressedRule{}
	for _, c := range slices.Concat(lines.oldLines(), lines.newLines()) {
		// a file that could not be read stands at no line, and silences nothing
		// that can be counted
		if c.Line == 0 {
			continue
		}
		for _, x := range s.judge(c) {
			n := counts[x.rule.ID]
			n.Rule, n.Count = x.rule.ID, n.Count+1
			if !x.cleared {
				n.Uncited++
			}
			counts[x.rule.ID] = n
		}
	}
	out := []model.SuppressedRule{}
	for _, id := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, counts[id])
	}
	return out
}
