package project

// What a person is offered when init asks which parts to follow (S67): the
// release's layers with their parts, the ones the files show already ticked,
// and the base layer always on. And the summary before the yes: how many of the
// release's rules apply to the choice, how many a tool holds and how many only
// review text holds.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// BaseLayer is the slug of the layer every project follows: its parts are
// ticked, and no answer takes them off.
const BaseLayer = "base"

// Choices is the picker for st: every part ticked that is in the base layer,
// or whose slug is a kind the files show.
func Choices(st model.Structure, kinds []string) []model.LayerChoice {
	out := make([]model.LayerChoice, 0, len(st.Layers))
	for _, l := range st.Layers {
		lc := model.LayerChoice{Slug: l.Slug, Name: l.Name}
		for _, p := range l.Parts {
			always := l.Slug == BaseLayer
			lc.Parts = append(lc.Parts, model.PartChoice{Slug: p.Slug, Name: p.Name, Always: always, On: always || slices.Contains(kinds, p.Slug)})
		}
		out = append(out, lc)
	}
	return out
}

// Ticked are the slugs of the parts the picker holds on, in its order.
func Ticked(cs []model.LayerChoice) []string {
	var out []string
	for _, l := range cs {
		for _, p := range l.Parts {
			if p.On {
				out = append(out, p.Slug)
			}
		}
	}
	return out
}

// Pick is the picker after an answer: the numbers, counted from 1 down the
// layers in order, name the parts that are ticked, and every other part not in
// the base layer is not. A number outside the picker is an error, named by its
// position. An empty answer keeps the picker as it is.
func Pick(cs []model.LayerChoice, answer []int) ([]model.LayerChoice, int) {
	if len(answer) == 0 {
		return cs, 0
	}
	n := 0
	for _, l := range cs {
		n += len(l.Parts)
	}
	for _, a := range answer {
		if a < 1 || a > n {
			return cs, a
		}
	}
	out := make([]model.LayerChoice, len(cs))
	at := 0
	for i, l := range cs {
		out[i] = model.LayerChoice{Slug: l.Slug, Name: l.Name, Parts: slices.Clone(l.Parts)}
		for j := range out[i].Parts {
			at++
			p := &out[i].Parts[j]
			p.On = p.Always || slices.Contains(answer, at)
		}
	}
	return out, 0
}

// Count is the rules of book that apply to a project that follows parts and
// declares kinds: active ones whose part is followed and whose own scope names
// a followed part and a declared kind, or none. A rule a tool holds has a
// binding that is on and below the review rung; any other applying rule is held
// by review text alone. Paths are not read: a rule scoped to some folders
// applies to the project, and where it is judged is the check's.
func Count(book model.Book, parts, kinds []string) model.Counts {
	var c model.Counts
	for _, r := range book.Rules {
		if !InForce(r, parts, kinds) {
			continue
		}
		c.Apply++
		if heldByATool(r) {
			c.Tool++
		} else {
			c.Review++
		}
	}
	return c
}

// InForce says whether r holds in a project that follows parts and declares kinds, as Count counts it.
func InForce(r model.Rule, parts, kinds []string) bool {
	part, _, _ := strings.Cut(string(r.ID), ".")
	if r.Status != model.Active || !slices.Contains(parts, part) {
		return false
	}
	sc := r.Scope
	return sc == nil ||
		(len(sc.Parts) == 0 || sharesOne(sc.Parts, parts)) && (len(sc.Kinds) == 0 || len(kinds) == 0 || sharesOne(sc.Kinds, kinds))
}

func sharesOne(a, b []string) bool {
	return slices.ContainsFunc(a, func(s string) bool { return slices.Contains(b, s) })
}

func heldByATool(r model.Rule) bool {
	return slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
		return b.Severity != model.SeverityOff && b.Rung < model.MaxRung
	})
}
