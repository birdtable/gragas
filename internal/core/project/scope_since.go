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
	return ScopeFrom(append(s.Declared(), tags...)).Implying(imp)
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
// now does not, and putting back the tags taken out would, those in answered
// aside: a rule that needs one of these is answered for. A tag that
// takes no must rule with it is no loss, and nor is a rule that a tag added
// since lifts by an exemption, which is not out of scope.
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
		if a.Verdict != InScope || now.Applies(r).Verdict != OutOfScope || back.Applies(r).Verdict == OutOfScope {
			continue
		}
		if _, left := a.LeftOutAt(dir); left {
			continue
		}
		lost.Rules = append(lost.Rules, r.ID)
		for i := range out {
			// it brings the rule back by itself, or nothing does without it
			named[i] = named[i] || alone[i].Applies(r).Verdict != OutOfScope || others[i].Applies(r).Verdict == OutOfScope
		}
	}
	for i, t := range out {
		if named[i] {
			lost.Tags = append(lost.Tags, t)
		}
	}
	return lost
}

// NestedAt are the nested projects of a commit that holds the files paths: at
// reads one of them, as Since asks it.
func NestedAt(names port.FileNames, l Loaded, paths []string, at func(pin string) ([]byte, error)) (Nested, error) {
	held, err := Nested{Projects: nestedDirs(l, paths)}.Since(names, l, at)
	return Nested{Projects: held.Projects}, err
}
