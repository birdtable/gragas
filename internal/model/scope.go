package model

import (
	"slices"
	"strings"
)

// SameScope says whether two rules apply where they did: the scope, the files
// the rule is about and the exemptions, an absent list being an empty one. An exemption that holds both
// paths and kinds means a path and a kind together, and a rulebook's tables
// take one of the two to an exemption. So two lists written differently, while
// either holds such an exemption, are not the same scope: the release may have
// widened it, and the diff fails closed.
func SameScope(a, b Rule) bool {
	as, bs := RuleScope{}, RuleScope{}
	if a.Scope != nil {
		as = *a.Scope
	}
	if b.Scope != nil {
		bs = *b.Scope
	}
	if !slices.Equal(as.Parts, bs.Parts) || !slices.Equal(as.Paths, bs.Paths) || !slices.Equal(as.Kinds, bs.Kinds) || !slices.Equal(as.Tags, bs.Tags) || !slices.Equal(a.Files, b.Files) {
		return false
	}
	if slices.EqualFunc(a.Exemptions, b.Exemptions, sameExemption) {
		return true
	}
	if together(a.Exemptions) || together(b.Exemptions) {
		return false
	}
	ap, ak := exempted(a)
	bp, bk := exempted(b)
	return slices.Equal(ap, bp) && slices.Equal(ak, bk)
}

// SameSentence says whether two rules are worded alike, for a line a person
// reads: no verdict stands on it.
func SameSentence(a, b Rule) bool { return a.Statement == b.Statement }

// sameExemption is whether two exemptions are written alike, the reason apart:
// it is display only.
func sameExemption(a, b Exemption) bool {
	return slices.Equal(a.Paths, b.Paths) && slices.Equal(a.Kinds, b.Kinds) && slices.Equal(a.Tags, b.Tags)
}

// together is whether an exemption of es holds both paths and kinds.
func together(es []Exemption) bool {
	return slices.ContainsFunc(es, func(e Exemption) bool { // tags of two dimensions, or tags with anything else, hold together
		tagged := len(e.Tags) > 0 && (len(e.Paths) > 0 || len(e.Kinds) > 0 || len(e.Tags) > 1)
		return tagged || len(e.Paths) > 0 && len(e.Kinds) > 0
	})
}

// exempted are the paths and the kinds a rule is exempt from, each in the order
// the rule lists them. Which exemption lists a path or a tag is not what a
// release changed; the kinds of one exemption stay together, since it lifts a
// rule only where it covers every kind of a folder.
func exempted(r Rule) (paths, kinds []string) {
	for _, e := range r.Exemptions {
		paths = append(paths, e.Paths...)
		if len(e.Kinds) > 0 {
			kinds = append(kinds, strings.Join(e.Kinds, " ")) // no slug holds a space
		}
		// a tag alone lifts as a kind alone does, and no kind slug holds a colon
		kinds = append(kinds, e.Tags...)
	}
	return paths, kinds
}
