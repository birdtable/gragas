package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// plainPin is v as the judge of a member's value reads it: an object is a map
// and every number a float64.
func plainPin(v any) any {
	switch x := v.(type) {
	case *ordered.Map:
		out := make(map[string]any, x.Len())
		for _, k := range x.Keys() {
			out[k] = plainPin(x.Val(k))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, el := range x {
			out[i] = plainPin(el)
		}
		return out
	case int64:
		return float64(x)
	}
	return v
}

// entryTree is e as an entry of rulebooks holds it.
func entryTree(e model.PinEntry) *ordered.Map {
	entry := ordered.NewMap(0)
	entry.Set("name", e.Rulebook, 0)
	if e.Version != "" {
		entry.Set("version", e.Version, 0)
	}
	entry.Set("source", e.Source, 0)
	if len(e.Publishers) > 0 {
		entry.Set("publishers", texts(e.Publishers), 0)
	}
	if e.Places != nil {
		entry.Set("places", orderedValue(e.Places), 0)
	}
	if len(e.Take) > 0 {
		entry.Set("take", takeTree(e.Take), 0)
	}
	return entry
}

// pinTree is p as the pin holds it: format, the rulebooks' entries, then the
// project's tags. A member p leaves empty is left out.
func pinTree(p model.Pin) *ordered.Map {
	var books []any
	for _, e := range p.Entries() {
		books = append(books, entryTree(e))
	}
	format := p.Format
	if format == 0 {
		format = PinFormat
	}
	out := ordered.NewMap(0)
	out.Set("format", int64(format), 0)
	out.Set("rulebooks", books, 0)
	out.Set("tags", texts(p.Tags), 0)
	if p.Private {
		out.Set(privateKey, true, 0)
	}
	if p.Own != "" {
		out.Set(ownKey, p.Own, 0)
		out.Set(nameKey, p.Name, 0)
	}
	if len(p.Levels) > 0 {
		out.Set(levelMember, levelTree(p.Levels), 0)
	}
	if len(p.Changes) > 0 {
		out.Set(changeMember, changeTree(p.Changes), 0)
	}
	if len(p.Same) > 0 {
		out.Set(sameMember, sameTree(p.Same), 0)
	}
	if len(p.Prefer) > 0 {
		out.Set(preferMember, texts(p.Prefer), 0)
	}
	if len(p.Require) > 0 {
		out.Set(requireMember, texts(p.Require), 0)
	}
	if len(p.NotOurRenderings) > 0 {
		entries := make([]any, len(p.NotOurRenderings))
		for i, e := range p.NotOurRenderings {
			m := ordered.NewMap(0)
			m.Set("folder", e.Folder, 0)
			if e.Reason != "" {
				m.Set("reason", e.Reason, 0)
			}
			entries[i] = m
		}
		out.Set(renderingsKey, entries, 0)
	}
	return out
}

// takeTree is the take member as the pin holds it, a member left empty left out.
func takeTree(takes []model.Take) []any {
	out := make([]any, len(takes))
	for i, k := range takes {
		m := ordered.NewMap(0)
		if k.Rule != "" {
			m.Set("rule", k.Rule, 0)
		} else {
			m.Set("subject", k.Subject, 0)
		}
		if len(k.In) > 0 {
			m.Set("in", texts(k.In), 0)
		}
		out[i] = m
	}
	return out
}

func texts(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

// orderedValue is a place's value, or all of them, with each object's members
// in byte order: the order of one that is new to the file.
func orderedValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := ordered.NewMap(0)
		names := make([]string, 0, len(x))
		for k := range x {
			names = append(names, k)
		}
		slices.Sort(names)
		for _, k := range names {
			out.Set(k, orderedValue(x[k]), 0)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, el := range x {
			out[i] = orderedValue(el)
		}
		return out
	case []string:
		return texts(x)
	}
	return v
}

// pinText is a pin's file: indented by two spaces, a newline at its end.
func pinText(v any) string { return ordered.JSON(v, 2) + "\n" }
