package link

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// apartStatements are the statements of one entry, each the bindings that state
// it alike, where every two bindings of different statements are of rules that
// each apply somewhere the other doesn't, neither tightening the other: no one
// place then has to hold both, or a project that does is told so by its build.
func apartStatements(book model.Book, hs []held, r Rank) (model.Apart, bool) {
	groups := statementsOf(hs, r)
	if len(groups) < 2 {
		return model.Apart{}, false
	}
	implied := impliedTags(book.Vocabulary)
	always := everywhere(book.Vocabulary)
	out := model.Apart{Statements: make([][]model.BindingRef, len(groups))}
	active := 0
	for i, g := range groups {
		for _, other := range groups[i+1:] {
			if !allApart(g, other, implied, always) {
				return model.Apart{}, false
			}
		}
		for _, h := range g {
			out.Statements[i] = append(out.Statements[i], h.ref())
		}
		if slices.ContainsFunc(g, func(h held) bool { return !h.trial() }) {
			active, out.Stands = active+1, i+1
		}
	}
	if active != 1 {
		out.Stands = 0
	}
	return out, true
}

// statementsOf are hs by what they state: those of one value, severity and
// options that join, together.
func statementsOf(hs []held, r Rank) [][]held {
	var groups [][]held
	for _, h := range hs {
		i := slices.IndexFunc(groups, func(g []held) bool {
			_, joins := joinOf(append(slices.Clone(g), h))
			return joins && sameVerdict(r, g[0], h)
		})
		if i < 0 {
			i, groups = len(groups), append(groups, nil)
		}
		groups[i] = append(groups[i], h)
	}
	return groups
}

// allApart is whether the rule of each of one and that of each of other apply
// apart. A binding that tightens a rule states that rule's entry, so the two
// never do.
func allApart(one, other []held, implied map[string][]string, always map[string]bool) bool {
	return !slices.ContainsFunc(one, func(a held) bool {
		return slices.ContainsFunc(other, func(b held) bool {
			x, y := needsOf(a.rule, always), needsOf(b.rule, always)
			return a.b.Tightens == b.rule.ID || b.b.Tightens == a.rule.ID || insideOf(x, y, implied) || insideOf(y, x, implied)
		})
	})
}

// needsOf is what a folder must be for r to apply there: one tag of each list.
// It is the rule's part, the first word of its id, and its scope's parts, kinds
// and tags of each other dimension. A list with a tag every folder is, is no
// need. Its paths and exemptions are not read, so two rules apart by those
// alone are not apart.
func needsOf(r model.Rule, always map[string]bool) [][]string {
	part, _, _ := strings.Cut(string(r.ID), ".")
	out := [][]string{{model.TagName(model.PartDimension, part)}}
	sc := r.Scope
	if sc == nil {
		return without(out, always)
	}
	of := func(dimension string, names []string) {
		if len(names) == 0 {
			return
		}
		tags := make([]string, len(names))
		for i, n := range names {
			tags[i] = model.TagName(dimension, n)
		}
		out = append(out, tags)
	}
	of(model.PartDimension, sc.Parts)
	of(model.KindDimension, sc.Kinds)
	by := map[string][]string{}
	for _, t := range sc.Tags {
		dimension, _, _ := strings.Cut(t, ":")
		by[dimension] = append(by[dimension], t)
	}
	for _, tags := range by {
		out = append(out, tags)
	}
	return without(out, always)
}

// without is the lists of needs that none of always meets.
func without(needs [][]string, always map[string]bool) [][]string {
	return slices.DeleteFunc(needs, func(list []string) bool {
		return slices.ContainsFunc(list, func(tag string) bool { return always[tag] })
	})
}

// everywhere are the tags every folder is: the base layer and its parts, those
// that imply it themselves. A part that only builds on one of them is not.
func everywhere(v model.Vocabulary) map[string]bool {
	out := map[string]bool{model.TagName("layer", model.BaseLayer): true}
	for _, t := range v.Tags {
		if t.Dimension == model.PartDimension && slices.Contains(t.Implies, model.BaseLayer) {
			out[model.TagName(t.Dimension, t.ID)] = true
		}
	}
	return out
}

// insideOf is whether every folder that is what a needs is what b needs too: for
// each list of b, a has a list each of whose tags is in it or implies one that
// is.
func insideOf(a, b [][]string, implied map[string][]string) bool {
	for _, want := range b {
		is := func(tag string) bool {
			return slices.Contains(want, tag) || slices.ContainsFunc(implied[tag], func(t string) bool { return slices.Contains(want, t) })
		}
		if !slices.ContainsFunc(a, func(have []string) bool {
			return !slices.ContainsFunc(have, func(tag string) bool { return !is(tag) })
		}) {
			return false
		}
	}
	return true
}

// impliedTags is, for each tag of v, every tag it implies, directly or through
// another.
func impliedTags(v model.Vocabulary) map[string][]string {
	names, next := map[string]string{}, map[string][]string{}
	for _, t := range v.Tags {
		names[t.ID], next[t.ID] = model.TagName(t.Dimension, t.ID), t.Implies
	}
	out := map[string][]string{}
	for _, t := range v.Tags {
		seen := map[string]bool{t.ID: true}
		for todo := slices.Clone(t.Implies); len(todo) > 0; todo = todo[1:] {
			if id := todo[0]; !seen[id] {
				seen[id] = true
				out[names[t.ID]] = append(out[names[t.ID]], names[id])
				todo = append(todo, next[id]...)
			}
		}
	}
	return out
}
