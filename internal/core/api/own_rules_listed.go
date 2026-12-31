package coreapi

// What check says of a project's own rules and of the rules they replace.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// replacedRule is a rule of the rulebook an own rule takes out.
type replacedRule struct {
	rule   model.Rule
	by     model.RuleID
	reason string
}

// listReplaced lists each replaced rule as a skip with no last day is listed,
// and each replaces among rules that does not hold yet.
func listReplaced(out model.ProjectCheck, replaced []replacedRule, rules []model.Rule) model.ProjectCheck {
	for _, r := range rules {
		if r.Own && r.Replaces != nil && (r.Status == model.Proposed || r.Status == model.Trial) {
			out.Exempt = append(out.Exempt, "replaces of "+string(r.Replaces.Rule)+": it still holds; your own "+string(r.ID)+" replaces it once that rule is active")
		}
	}
	for _, r := range replaced {
		out.Exempt = append(out.Exempt, "replaces of "+string(r.rule.ID)+": left out by your own "+string(r.by)+" because "+r.reason)
	}
	return out
}

// listedOwn names on each own row the pin's name as where it is from, and adds
// a row for each replaced rule.
func listedOwn(rows []model.ListedRule, name string, from holdsFrom) []model.ListedRule {
	for i := range rows {
		if rows[i].Own {
			rows[i].From = name
		}
	}
	for _, r := range from.replaced {
		rows = append(rows, model.ListedRule{
			Rule: r.rule.ID, From: ruleFrom(from.book, r.rule.ID), Strength: r.rule.Strength, Status: r.rule.Status, State: model.StateLeftOut,
			Differences: []model.RuleDifference{{Kind: model.DiffLeftOut, Path: ".", Reason: from.mask(r.reason)}},
		})
	}
	slices.SortFunc(rows, func(a, b model.ListedRule) int { return strings.Compare(string(a.Rule), string(b.Rule)) })
	return rows
}

// releasedRules are the rules of the pinned release alone: no own rule, and
// each replaced one as it was. A list since a ref compares releases.
func releasedRules(from holdsFrom) []model.Rule {
	out := slices.DeleteFunc(slices.Clone(from.book.Rules), func(r model.Rule) bool { return r.Own })
	for _, r := range from.replaced {
		out = append(out, r.rule)
	}
	return out
}
