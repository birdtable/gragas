package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// mustOnly marks as advisory each finding of a rule that is no must rule in
// force: a should or may rule, or a rule on trial (S40). Only the kinds that
// say a rule is not held are so marked, and a finding whose rule the book does
// not have keeps failing.
func mustOnly(book model.Book, findings []model.GateFinding) {
	held := []model.GateKind{model.GateToolConfig, model.GateTierContract, model.GateProjectCheckMissing, model.GateNotJudged}
	soft := map[model.RuleID]bool{}
	for _, r := range book.Rules {
		if softRule(r) {
			soft[r.ID] = true
			for _, a := range r.Aliases {
				soft[a] = true
			}
		}
	}
	for i, f := range findings {
		if soft[f.Rule] && slices.Contains(held, f.Kind) {
			findings[i].Advisory = true
		}
	}
}

// softRule says r fails no run: a should, a may or a trial one.
func softRule(r model.Rule) bool {
	return r.Strength == model.Should || r.Strength == model.May || r.Status == model.Trial
}

// mustHeldBy are the must rules in force that one of the tools holds by a
// binding in play, less those a live exception waives.
func mustHeldBy(book model.Book, inPlay []audit.Binding, tools []string, waived func(rule string) (string, bool)) []model.RuleID {
	held := map[string]bool{}
	for _, b := range inPlay {
		if slices.Contains(tools, b.Tool) {
			held[b.Rule] = true
		}
	}
	var out []model.RuleID
	for _, r := range book.Rules {
		if _, ok := waived(string(r.ID)); !ok && r.Strength == model.Must && r.Status == model.Active && held[string(r.ID)] {
			out = append(out, r.ID)
		}
	}
	return out
}
