package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// SameRule is whether was and now, as two releases have them, are one rule.
type SameRule func(was, now model.Rule) bool

// Reached is the rule that name, as a line of the project writes it, would
// stand for after the move from the rules old to now, where that is another
// rule than the one it stood for: the rule of now that answers to name, or the
// one that the rule it named is followed to. A name that no rule of old answers
// to was written for none of now. A name that no rule of now answers to, of a
// rule that is gone, reaches none. same says whether two rules are one.
func Reached(old, now []model.Rule, same SameRule, name string) (model.RuleID, bool) {
	before, after := indexRules(old), indexRules(now)
	was, named := lineRule(before, old, name), lineRule(after, now, name)
	if was == nil {
		if named == nil {
			return "", false
		}
		return named.ID, true
	}
	for _, to := range []*model.Rule{named, after.find(was.ID)} {
		if to != nil && !same(*was, *to) {
			return to.ID, true
		}
	}
	return "", false
}

// lineRule is the rule of rules that a line's name stands for, nil for none:
// by its id, by an old id, or as <book>:<id> of a rule that rulebook shares.
func lineRule(ix ruleIndex, rules []model.Rule, name string) *model.Rule {
	if r := ix.find(model.RuleID(name)); r != nil {
		return r
	}
	book, local, later := model.RuleID(name).Booked()
	if !later {
		return nil
	}
	i := slices.IndexFunc(rules, func(r model.Rule) bool {
		named := func(id model.RuleID) bool { return bareID(id) == string(local) }
		return slices.Contains(r.Books, book) && (named(r.ID) || slices.ContainsFunc(r.Aliases, named))
	})
	if i < 0 {
		return nil
	}
	return &rules[i]
}
