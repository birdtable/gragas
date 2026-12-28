package coreapi

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// ErrNotInBook is a word of a prove filter that names no rule and no part of
// the rulebook: the run is not guessed at, it ends usage naming the word.
var ErrNotInBook = errors.New("names no rule and no part of the rulebook")

// proveChosen is the rules a prove filter holds the run to, by id, or nil for
// no filter: every rule. A word is a rule's id or one of its aliases, or a
// part's slug or one of its aliases, which holds every rule whose id begins
// with that part's slug or alias, since an id keeps the slug it was born
// under (model.Part). A word that is neither is ErrNotInBook.
func proveChosen(book model.Book, only []string) (map[model.RuleID]bool, error) {
	if len(only) == 0 {
		return nil, nil
	}
	chosen := map[model.RuleID]bool{}
	for _, w := range only {
		if r, ok := ruleNamed(book.Rules, w); ok {
			chosen[r] = true
			continue
		}
		slugs, ok := partNamed(book.Structure, w)
		if !ok {
			return nil, fmt.Errorf("%q %w", ShownWord(w), ErrNotInBook)
		}
		for _, r := range book.Rules {
			first, _, _ := strings.Cut(string(r.ID), ".")
			if slices.Contains(slugs, first) {
				chosen[r.ID] = true
			}
		}
	}
	return chosen, nil
}

// ruleNamed is the id of the rule w is the id or an alias of.
func ruleNamed(rules []model.Rule, w string) (model.RuleID, bool) {
	for _, r := range rules {
		if string(r.ID) == w || slices.Contains(r.Aliases, model.RuleID(w)) {
			return r.ID, true
		}
	}
	return "", false
}

// partNamed is the slug and the aliases of the part w is the slug or an alias
// of.
func partNamed(s model.Structure, w string) ([]string, bool) {
	for _, l := range s.Layers {
		for _, p := range l.Parts {
			if p.Slug == w || slices.Contains(p.Aliases, w) {
				return append([]string{p.Slug}, p.Aliases...), true
			}
		}
	}
	return nil, false
}

// bindsChosen is whether any rule chosen has a binding; chosen nil is every
// rule.
func bindsChosen(book model.Book, chosen map[model.RuleID]bool) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		return len(r.Bindings) > 0 && (chosen == nil || chosen[r.ID])
	})
}

// proveOnly splits jobs by the rules chosen: the jobs of the chosen rules'
// cases, and the cell keys of every other case, whose cells the run keeps as
// they stand, fresh or not. chosen nil is every rule, and keeps nothing apart.
//
// A job with a chosen case that places examples keeps every case that places
// one, of any rule: a cell's inputs hold all the placed cases of its job
// (proof.Inputs), so one keyed beside the chosen alone would be stale to every
// later read. Narrow then leaves out the folders that hold no chosen case.
func proveOnly(jobs []proof.Job, chosen map[model.RuleID]bool) ([]proof.Job, map[model.CellKey]bool) {
	if chosen == nil {
		return jobs, nil
	}
	var in []proof.Job
	outside := map[model.CellKey]bool{}
	for _, j := range jobs {
		held := j
		held.Cases = nil
		placed := slices.ContainsFunc(j.Cases, func(c proof.Case) bool { return chosen[c.Rule] && proof.Places(c) })
		for _, c := range j.Cases {
			if chosen[c.Rule] || placed && proof.Places(c) {
				held.Cases = append(held.Cases, c)
				continue
			}
			outside[model.CellKey{Binding: proof.BindingText(c.Binding.Ref(c.Rule)), ToolVersion: j.Version}] = true
		}
		if len(held.Cases) > 0 {
			in = append(in, held)
		}
	}
	return in, outside
}

// alongside is how many cases of jobs are of rules not chosen; chosen nil is
// every rule.
func alongside(jobs []proof.Job, chosen map[model.RuleID]bool) int {
	n := 0
	for _, j := range jobs {
		for _, c := range j.Cases {
			if chosen != nil && !chosen[c.Rule] && !c.Left {
				n++
			}
		}
	}
	return n
}

// cellsAt are the cells of grid whose keys are in keys.
func cellsAt(grid []model.Cell, keys map[model.CellKey]bool) []model.Cell {
	var out []model.Cell
	for _, c := range grid {
		if keys[c.Key()] {
			out = append(out, c)
		}
	}
	return out
}
