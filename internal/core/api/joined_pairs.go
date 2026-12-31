package coreapi

// The example pairs of the rules of a join, which holds none of its own.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// examplesOf is where the example pairs of a rule of a join are read: a join
// holds no pair, so they are in the release of the rulebook the rule's id
// names, under the id written there.
type examplesOf func(model.RuleID) (model.Root, model.RuleID)

// releaseExamples is examplesOf for the release got, one or a join.
func releaseExamples(got pinnedRelease) examplesOf {
	return func(id model.RuleID) (model.Root, model.RuleID) {
		if got.entries == nil {
			return got.held.Root, id
		}
		if book, local, later := id.Booked(); later {
			if i := slices.IndexFunc(got.entries, func(e pinnedRelease) bool { return e.pin.rulebook == book }); i > 0 {
				return got.entries[i].held.Root, local
			}
		}
		return got.entries[0].held.Root, id
	}
}

// projectExamples is examplesOf for the releases the project l was loaded at.
func projectExamples(l project.Loaded) examplesOf {
	return func(id model.RuleID) (model.Root, model.RuleID) {
		if book, local, later := id.Booked(); later {
			if i := slices.IndexFunc(l.Pin.Entries(), func(e model.PinEntry) bool { return e.Rulebook == book }); i >= 0 {
				return l.Of(i).Rulebook, local
			}
		}
		return l.Rulebook, id
	}
}

// loadPairs is proof.LoadPairs of rules, each read where of finds it: the pairs
// and the findings come back under the ids rules has, the pairs in the order of
// the rules.
func loadPairs(p port.Ports, say proof.Say, of examplesOf, rules []model.Rule) (proof.Loaded, error) {
	var roots []model.Root
	at := map[model.Root][]model.Rule{}
	joined := map[model.Root]map[model.RuleID]model.RuleID{}
	order := map[model.RuleID]int{}
	prefix := map[model.Root]string{} // what the join writes a release's ids under
	for i, r := range rules {
		order[r.ID] = i
		root, local := of(r.ID)
		if joined[root] == nil {
			roots, joined[root] = append(roots, root), map[model.RuleID]model.RuleID{}
		}
		joined[root][local] = r.ID
		prefix[root] = strings.TrimSuffix(string(r.ID), string(local))
		r.ID = local
		at[root] = append(at[root], r)
	}
	var out proof.Loaded
	for _, root := range roots {
		loaded, err := proof.LoadPairs(say, p.Tree, p.FileNames, root, at[root])
		if err != nil {
			return proof.Loaded{}, fmt.Errorf("read a release's pairs: %w", err)
		}
		for _, pair := range loaded.Pairs {
			pair.Rule = joined[root][pair.Rule]
			out.Pairs = append(out.Pairs, pair)
		}
		for _, f := range loaded.Findings {
			// one of a rule not asked for here is that rulebook's still
			if id, asked := joined[root][f.Rule]; asked {
				f.Rule = id
			} else if f.Rule != "" {
				f.Rule = model.RuleID(prefix[root]) + f.Rule
			}
			out.Findings = append(out.Findings, f)
		}
	}
	slices.SortStableFunc(out.Pairs, func(a, b proof.Pair) int { return order[a.Rule] - order[b.Rule] })
	return out, nil
}
