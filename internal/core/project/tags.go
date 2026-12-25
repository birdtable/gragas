package project

// The tags a project declares, and what else it has by them: a tag that implies
// another counts as having it.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Implications are, for each tag that implies others, every tag it implies,
// directly or through another: each dimension:name, as a pin declares it.
type Implications map[string][]string

// TagName is a tag of the rulebook as a project declares it: a part's tag is
// its slug, and a kind's is "kind." and its slug.
func TagName(dimension, tag string) string {
	return dimension + ":" + strings.TrimPrefix(tag, model.KindDimension+".")
}

// ImplicationsOf are the implications of v's tags.
func ImplicationsOf(v model.Vocabulary) Implications {
	names, implies := map[string]string{}, map[string][]string{}
	for _, t := range v.Tags {
		names[t.ID], implies[t.ID] = TagName(t.Dimension, t.ID), t.Implies
	}
	out := Implications{}
	for _, t := range v.Tags {
		var reached []string
		seen := map[string]bool{t.ID: true}
		for next := slices.Clone(t.Implies); len(next) > 0; next = next[1:] {
			if id := next[0]; !seen[id] {
				seen[id] = true
				reached = append(reached, names[id])
				next = append(next, implies[id]...)
			}
		}
		if len(reached) > 0 {
			slices.Sort(reached)
			out[names[t.ID]] = reached
		}
	}
	return out
}

// ScopeFrom is the scope of the declared tags, each dimension:name.
func ScopeFrom(tags []string) Scope {
	var s Scope
	for _, t := range tags {
		s.add(t)
	}
	return s
}

// Implying is s with every tag that one of its own implies.
func (s Scope) Implying(imp Implications) Scope {
	declared := append(model.DeclaredTags(s.Parts, s.Kinds), s.Tags...)
	s.Parts, s.Kinds, s.Tags = slices.Clone(s.Parts), slices.Clone(s.Kinds), slices.Clone(s.Tags)
	for _, t := range declared {
		for _, more := range imp[t] {
			s.add(more)
		}
	}
	return s
}

// DeclaredScope is what a project that declares tags has in book.
func DeclaredScope(book model.Book, tags []string) Scope {
	return ScopeFrom(tags).Implying(ImplicationsOf(book.Vocabulary))
}

// add declares the tag t in its place, once.
func (s *Scope) add(t string) {
	once := func(list *[]string, v string) {
		if !slices.Contains(*list, v) {
			*list = append(*list, v)
		}
	}
	switch dimension, name, _ := strings.Cut(t, ":"); dimension {
	case model.PartDimension:
		once(&s.Parts, name)
	case model.KindDimension:
		once(&s.Kinds, name)
	default:
		once(&s.Tags, t)
	}
}
