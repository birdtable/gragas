package link

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// SameRule is whether was and now, the older release's rule first, are one
// rule: both of the same rulebook, their From, with one id or the older one's
// among the old ids of the newer; or with one id and all their content equal,
// From and the old ids aside. An id that was an old id of was and is now's own
// is a new rule's. A later rulebook's name before an id is not part of it.
func SameRule(was, now model.Rule) bool {
	bare := func(id model.RuleID) model.RuleID {
		if _, local, later := id.Booked(); later {
			return local
		}
		return id
	}
	held := func(old []model.RuleID, id model.RuleID) bool {
		return slices.ContainsFunc(old, func(a model.RuleID) bool { return bare(a) == id })
	}
	a, b := bare(was.ID), bare(now.ID)
	if was.From == now.From && (a == b || held(now.Aliases, a)) {
		return true
	}
	if a != b {
		return false
	}
	was.ID, was.From, was.Aliases, was.Books = a, "", nil, nil
	now.ID, now.From, now.Aliases, now.Books = a, "", nil, nil
	return model.SameRule(was, now)
}

// Across is SameRule for a rule as the release was has it and one as now has
// it, each release given by the identities of its rulebooks. It gives SameRule
// the two in the order of the rulebook or the base the rule was born in, which
// can go back while the release over it goes forward: the other way round where
// that has an older version in now, and as they are where the two versions have
// no order. Two rulebooks may stand on one base at different versions, so the
// version is read from a rulebook the two rules are of, one both name where
// there is one. Every reader that compares two releases asks through it.
func Across(was, now []model.RulebookIdentity) func(model.Rule, model.Rule) bool {
	return func(a, b model.Rule) bool {
		ofA, ofB := rulebooksOf(a, b)
		before, after := homeVersion(was, ofA, a.From), homeVersion(now, ofB, b.From)
		if model.VersionOrdered(before) && model.VersionOrdered(after) && model.CompareVersions(after, before) < 0 {
			return SameRule(b, a)
		}
		return SameRule(a, b)
	}
}

// rulebooksOf are the rulebooks a and b are read in: the first that both name,
// or else the first each names; "" in a release of one.
func rulebooksOf(a, b model.Rule) (ofA, ofB string) {
	for _, name := range a.Books {
		if slices.Contains(b.Books, name) {
			return name, name
		}
	}
	first := func(names []string) string {
		if len(names) == 0 {
			return ""
		}
		return names[0]
	}
	return first(a.Books), first(b.Books)
}

// homeVersion is, in the rulebook called name of a release with the identities
// of, the version of the base called from, or the rulebook's own where it has
// no base of that name; "" for no such rulebook. Name "" is the first.
func homeVersion(of []model.RulebookIdentity, name, from string) string {
	i := slices.IndexFunc(of, func(id model.RulebookIdentity) bool { return name == "" || id.Name == name })
	if i < 0 {
		return ""
	}
	bases := slices.Clone(of[i].Bases)
	if of[i].Base != nil {
		bases = append(bases, *of[i].Base)
	}
	if at := slices.IndexFunc(bases, func(b model.Base) bool { return b.Name == from }); at >= 0 {
		return bases[at].Version
	}
	return of[i].Version
}
