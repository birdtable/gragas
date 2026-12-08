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
