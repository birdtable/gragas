package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// oldIDRefusals refuses what a project's line would be misread by after it
// takes the release of is, the rules of the release before being was: an id,
// current or old, that stands on another rule than it stood on, and an old id
// that a rule which is still there no longer has.
func oldIDRefusals(was, is []model.Rule, one project.SameRule) []model.BundleRefusal {
	var out []model.BundleRefusal
	refuse := func(rule model.RuleID, why string) {
		out = append(out, model.BundleRefusal{Subject: "rule " + model.Shown(string(rule)), Why: why})
	}
	for _, now := range is {
		for _, name := range append([]model.RuleID{now.ID}, now.Aliases...) {
			i := slices.IndexFunc(was, func(r model.Rule) bool { return hasID(r, name) })
			// a name the release before had no rule for is new, and free
			_, other := project.Reached(was, is, one, string(name))
			if i >= 0 && other {
				refuse(now.ID, "it has the id "+model.Shown(string(name))+", which was the rule "+model.Shown(string(was[i].ID))+
					" in the release before, another rule: give the id back; if it is the same rule, keep the id it had among its old ids; or change what a rule says one release after it goes to another layer")
			}
		}
	}
	for _, old := range was {
		same := func(r model.Rule) bool { return one(old, r) }
		if !slices.ContainsFunc(is, same) {
			continue
		}
		for _, alias := range old.Aliases {
			if !slices.ContainsFunc(is, func(r model.Rule) bool { return hasID(r, alias) }) {
				refuse(old.ID, "the old id "+model.Shown(string(alias))+" is gone and the rule is not: a project that names it would name no rule; keep it among the rule's old ids")
			}
		}
	}
	return out
}

// renamedRefusals are oldIDRefusals of next against prev, none for a first
// release.
func renamedRefusals(prev *model.Bundle, next model.Bundle) []model.BundleRefusal {
	if prev == nil {
		return nil
	}
	was, is := []model.RulebookIdentity{prev.Book.Identity}, []model.RulebookIdentity{next.Book.Identity}
	return oldIDRefusals(prev.Book.Rules, next.Book.Rules, link.Across(was, is))
}

// hasID is whether r has the id name, now or before.
func hasID(r model.Rule, name model.RuleID) bool {
	return r.ID == name || slices.Contains(r.Aliases, name)
}
