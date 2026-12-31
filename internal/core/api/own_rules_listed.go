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
	return asReleased(from.book.Rules, from.replaced)
}

// rulebookRules are the rules of rep's rulebooks, those that the project's own
// rules replace among them.
func rulebookRules(rep BookReport) []model.Rule {
	return asReleased(rep.Book.Rules, rep.replaced)
}

// asReleased are rules without the project's own, and with each of replaced.
func asReleased(rules []model.Rule, replaced []replacedRule) []model.Rule {
	out := slices.DeleteFunc(slices.Clone(rules), func(r model.Rule) bool { return r.Own })
	for _, r := range replaced {
		out = append(out, r.rule)
	}
	return out
}

// onlyOwn are the project's own rules among rules.
func onlyOwn(rules []model.Rule) []model.Rule {
	return slices.DeleteFunc(slices.Clone(rules), func(r model.Rule) bool { return !r.Own })
}

// releasesRead are the identities of the rulebooks of rep, read from got, which
// is nil where no release was.
func releasesRead(rep BookReport, got *pinnedRelease) []model.RulebookIdentity {
	if got != nil && len(got.entries) > 0 {
		return releaseIdentities(*got)
	}
	return []model.RulebookIdentity{rep.Book.Identity}
}
