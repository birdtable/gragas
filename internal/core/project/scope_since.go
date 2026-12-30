package project

// What a project's scope lost since an earlier commit: the must rules that the
// tags of then put in play and the tags of now do not, both on one release.

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Declared are the tags of s, each dimension:name: its parts, its kinds, then
// the rest.
func (s Scope) Declared() []string {
	return append(model.DeclaredTags(s.Parts, s.Kinds), s.Tags...)
}

// with is s with tags too, and all they imply.
func (s Scope) with(tags []string, imp Implications) Scope {
	own := slices.DeleteFunc(slices.Clone(s.Kinds), func(k string) bool { return slices.Contains(s.implied, k) })
	return ScopeFrom(append(append(model.DeclaredTags(s.Parts, own), s.Tags...), tags...)).Implying(imp)
}

// Lost is what a scope lost.
type Lost struct {
	// Tags are the tags taken out that took a rule with them, in the order
	// they were declared.
	Tags []string
	// Rules are the must rules that went, in the book's order.
	Rules []model.RuleID
}

// LostSince is what now, the scope of dir with what its tags imply, lost since
// was, the scope as it was declared. A rule is lost where was puts it in scope,
// now has it out of play, and putting back the tags taken out would not, those
// in answered aside: a rule that needs one of these is answered for. Out of
// play is out of scope, or lifted by an exemption, which with a kind taken out
// can begin to hold: it may then cover every kind left. A tag that takes no
// must rule with it is no loss, and nor is a rule that a tag added since lifts,
// which stays lifted with the old tags put back (LiftedSince). Rules are compared, not files:
// an exemption with paths that begins to hold lifts its files and is no loss.
func LostSince(was, now Scope, dir string, answered []string, rules []model.Rule, imp Implications) Lost {
	held := now.Declared()
	out := slices.DeleteFunc(was.Declared(), func(t string) bool { return slices.Contains(held, t) || slices.Contains(answered, t) })
	if len(out) == 0 {
		return Lost{}
	}
	before, back := was.Implying(imp), now.with(out, imp)
	alone, others := make([]Scope, len(out)), make([]Scope, len(out))
	for i, t := range out {
		alone[i] = now.with([]string{t}, imp)
		others[i] = now.with(slices.Concat(out[:i], out[i+1:]), imp)
	}
	var lost Lost
	named := make([]bool, len(out))
	for _, r := range rules {
		if r.Strength != model.Must || r.Status != model.Active {
			continue
		}
		a := before.Applies(r)
		if a.Verdict != InScope || !outOfPlay(now, r) || outOfPlay(back, r) {
			continue
		}
		if _, left := a.LeftOutAt(dir); left {
			continue
		}
		lost.Rules = append(lost.Rules, r.ID)
		for i := range out {
			// it brings the rule back by itself, or nothing does without it
			named[i] = named[i] || !outOfPlay(alone[i], r) || outOfPlay(others[i], r)
		}
	}
	for i, t := range out {
		if named[i] {
			lost.Tags = append(lost.Tags, t)
		}
	}
	return lost
}

// Lifted is a tag that was added, and the must rules it takes out of play, in
// the book's order.
type Lifted struct {
	Tag   string
	Rules []model.RuleID
}

// LiftedSince are the tags of now, the scope of dir with what its tags imply,
// that was, the scope as it was declared, did not have and that take must rules
// out of play: a rule was in scope then, and an exemption lifts it now. That is
// all an added tag can do to a rule in scope, since a rule's own scope asks for
// tags and never for the lack of one. A tag is named where it lifts the rule by
// itself, or where the others do not without it; where no tag does either, each
// is. One that another added tag implies is not named beside it. An exemption for some paths alone takes no
// rule out.
func LiftedSince(was, now Scope, dir string, rules []model.Rule, imp Implications) []Lifted {
	before := was.Implying(imp)
	held := before.Declared()
	added := slices.DeleteFunc(now.Declared(), func(t string) bool { return slices.Contains(held, t) })
	added = slices.DeleteFunc(slices.Clone(added), func(t string) bool {
		// two that imply each other keep the first
		return slices.ContainsFunc(added, func(by string) bool {
			return slices.Contains(imp[by], t) && (!slices.Contains(imp[t], by) || slices.Index(added, by) < slices.Index(added, t))
		})
	})
	out := make([]Lifted, len(added))
	alone, others := make([]Scope, len(added)), make([]Scope, len(added))
	for i, t := range added {
		out[i].Tag = t
		alone[i] = before.with([]string{t}, imp)
		others[i] = before.with(slices.Concat(added[:i], added[i+1:]), imp)
	}
	for _, r := range rules {
		if r.Strength != model.Must || r.Status != model.Active {
			continue
		}
		a := before.Applies(r)
		if a.Verdict != InScope || now.Applies(r).Verdict != Exempt {
			continue
		}
		if _, left := a.LeftOutAt(dir); left {
			continue
		}
		for _, i := range lifters(r, alone, others) {
			out[i].Rules = append(out[i].Rules, r.ID)
		}
	}
	return slices.DeleteFunc(out, func(l Lifted) bool { return len(l.Rules) == 0 })
}

// lifters are the added tags, by their place, that lift r: alone is the scope
// with that tag, others the one with every other added tag.
func lifters(r model.Rule, alone, others []Scope) []int {
	var by, all []int
	for i := range alone {
		all = append(all, i)
		if alone[i].Applies(r).Verdict == Exempt || others[i].Applies(r).Verdict != Exempt {
			by = append(by, i)
		}
	}
	if len(by) == 0 {
		// two exemptions that each need tags of their own: any of them is one
		return all
	}
	return by
}

// outOfPlay is whether s has r out of scope, or lifted by an exemption.
func outOfPlay(s Scope, r model.Rule) bool {
	v := s.Applies(r).Verdict
	return v == OutOfScope || v == Exempt
}

// NestedAt are the nested projects of a commit that holds the files paths: at
// reads one of them, as Since asks it.
func NestedAt(names port.FileNames, l Loaded, paths []string, at func(pin string) ([]byte, error)) (Nested, error) {
	held, err := Nested{Projects: nestedDirs(l, paths)}.Since(names, l, at)
	return Nested{Projects: held.Projects}, err
}
