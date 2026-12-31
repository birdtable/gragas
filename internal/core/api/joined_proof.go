package coreapi

// What each release of a join holds outside its book: its proof grid and the
// count of its rules on trial, each read from its own entry and named as the
// join writes the entry's rules.

import (
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// joinedIDs is the id the joined book of got writes rule id of its entry i
// under, as the join wrote it: a rule two later books share stands under the
// earlier one's name. An id the entry's book does not write is named as the
// join names such a one, under the entry's name.
func joinedIDs(got pinnedRelease) func(i int, id model.RuleID) model.RuleID {
	return func(i int, id model.RuleID) model.RuleID {
		if w, ok := got.ids[i][id]; ok {
			return w
		}
		if i > 0 {
			return model.RuleID(got.entries[i].pin.rulebook + ":" + string(id))
		}
		return id
	}
}

// gridOf is the proof grid of the held release got, and whether it holds one:
// for a join, the cells of every entry's release.
func gridOf(tree port.Tree, got pinnedRelease, decode proof.Decode) (model.ProofGrid, bool, error) {
	if got.entries == nil {
		return releaseGrid(tree, got.held, decode)
	}
	var out model.ProofGrid
	there := false
	id := joinedIDs(got)
	for i, e := range got.entries {
		grid, has, err := releaseGrid(tree, e.held, decode)
		if err != nil {
			return model.ProofGrid{}, false, err
		}
		for _, c := range grid.Cells {
			if rule, text, cut := strings.Cut(c.Binding, "#"); cut {
				c.Binding = string(id(i, model.RuleID(rule))) + "#" + text
			}
			out.Cells = append(out.Cells, c)
		}
		if out.TestedSet == nil {
			out.TestedSet = grid.TestedSet
		}
		there = there || has
	}
	return out, there, nil
}

// joinedTrials is releaseTrials of a join: each entry counts its own rules.
func joinedTrials(p port.Ports, got *pinnedRelease, contracts port.Schema) (model.Trials, error) {
	out := model.Trials{Releases: map[model.RuleID][]string{}}
	id := joinedIDs(*got)
	for i := range got.entries {
		e := &got.entries[i]
		counted, err := releaseTrials(p, e, contracts, e.whole.Unshown().Rules)
		if err != nil {
			return model.Trials{}, err
		}
		for rule, releases := range counted.Releases {
			named := id(i, rule)
			out.Releases[named] = appendOnce(out.Releases[named], releases)
		}
		if out.NotCounted == "" {
			out.NotCounted = counted.NotCounted
		}
	}
	return out, nil
}
