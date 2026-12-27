package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// unjudgedTools is a row for each tool that has bindings and no source among
// sources, and one for each binding of a tool that has a source when no
// source takes it (audit.Source.Takes), so that no binding is dropped without
// a word.
func unjudgedTools(bs []audit.Binding, sources []audit.Source, why string) []model.NotChecked {
	var out []model.NotChecked
	seen := map[string]bool{}
	for _, b := range bs {
		if seen[b.Tool] || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Tool == b.Tool }) {
			continue
		}
		seen[b.Tool] = true
		out = append(out, model.NotChecked{Tool: b.Tool, Bindings: countOf(bs, b.Tool), Msg: b.Tool + ": " + why})
	}
	for _, b := range bs {
		if seen[b.Tool] || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Takes(b) }) {
			continue
		}
		out = append(out, model.NotChecked{Tool: b.Tool, Bindings: 1, Msg: b.Tool + ": no reader of the tool holds the key " + b.Key + ", so " + b.Rule + " was not checked"})
	}
	return out
}

// notByContract are the bindings a reader of a tool's config is asked for.
func notByContract(bs []audit.Binding) []audit.Binding {
	return slices.DeleteFunc(slices.Clone(bs), audit.ByContract)
}

// contractRows say, of each rule the tier contract judges, that it was not
// checked, since the contract was not judged, for why.
func contractRows(bs []audit.Binding, why string) []model.NotChecked {
	var out []model.NotChecked
	for _, b := range bs {
		if audit.ByContract(b) {
			out = append(out, model.NotChecked{Tool: b.Tool, Bindings: 1, Msg: b.Tool + ": the tier contract was not judged, so " + b.Rule + " was not checked: " + why})
		}
	}
	return out
}

// uncitedRows say, of each rule bound to the key tiers that the table does not
// cite, that it was not checked: the contract judges the rules it cites alone.
func uncitedRows(bs []audit.Binding, cites func(string) bool) []model.NotChecked {
	var out []model.NotChecked
	for _, b := range bs {
		if audit.ByContract(b) && !cites(b.Rule) {
			out = append(out, model.NotChecked{Tool: b.Tool, Bindings: 1, Msg: b.Tool + ": the tier table does not cite " + b.Rule + ", so it was not checked"})
		}
	}
	return out
}

// countOf is how many of the bindings are the tool's.
func countOf(bs []audit.Binding, tool string) int {
	n := 0
	for _, b := range bs {
		if b.Tool == tool {
			n++
		}
	}
	return n
}
