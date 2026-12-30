package project

// The scope of an upgrade's plan: which of the rules a move changes are none of
// the project's, so that the plan names what the project meets and counts the
// rest.

import (
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
)

// elsewhere is whether a rule the move changes is none of the project's: out of
// scope in every package, as the rule was in the release From and as it is in
// the release To; nil is a release that does not hold it. old and now are the
// rules of the two. An exempt rule and an undecided one are the project's to
// know of. So is a rule replaced by one that is not elsewhere, or by one To does
// not hold: its line names the rule that takes its place. Where the packages of
// either release are not known, no rule is elsewhere.
func (in UpgradeInput) elsewhere(old, now ruleIndex, was, is *model.Rule) bool {
	if len(in.OldScopes) == 0 || len(in.NewScopes) == 0 {
		return false
	}
	seen := map[model.RuleID]bool{}
	for outOfAll(was, in.OldScopes) && outOfAll(is, in.NewScopes) {
		if is == nil || is.ReplacedBy == "" || seen[is.ID] {
			return true
		}
		seen[is.ID] = true
		if is = now.find(is.ReplacedBy); is == nil {
			return false
		}
		was, _ = old.before(*is)
	}
	return false
}

// outOfAll is whether r is out of scope in each of scopes; no rule is.
func outOfAll(r *model.Rule, scopes []Scope) bool {
	return r == nil || !slices.ContainsFunc(scopes, func(s Scope) bool { return s.Applies(*r).Verdict != OutOfScope })
}

// unlistedRules are the ids of the rules a plan counts and does not list, as the two
// releases have them. Decides: the changelog's entry of one is counted too
// (ActionLines).
type unlistedRules map[model.RuleID]bool

// add puts in the ids of a rule left out, was in the release From and is in the
// release To, whose rules are now; nil is a release that does not hold it. An id
// it had in From that another rule of To has is not its own any more, so that
// rule alone says whether the id is left out.
func (l unlistedRules) add(now ruleIndex, was, is *model.Rule) {
	if is != nil {
		l[is.ID] = true
	}
	if was != nil && now.byID[was.ID] == nil {
		l[was.ID] = true
	}
}

// elsewhereLine is the plan's line on the n rules that change and are none of
// the project's.
func elsewhereLine(n int) string {
	if n == 1 {
		return "1 rule changes that does not apply in this project, and is not listed"
	}
	return strconv.Itoa(n) + " rules change that do not apply in this project, and are not listed"
}
