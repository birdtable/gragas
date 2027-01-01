package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
)

// leftOut is each of the tool's bindings as not held: a config left out of the
// read may be the one that switches its rule off.
func leftOut(tool string, bs []audit.Binding) []audit.Judged {
	var out []audit.Judged
	for _, b := range bs {
		if b.Tool == tool {
			out = append(out, audit.Judged{Rule: b.Rule, Tool: b.Tool, Key: b.Key, Why: "a config of " + tool + " " + whyConfigLeft})
		}
	}
	return out
}

// whyConfigLeft ends the reason of a binding whose config was left out.
const whyConfigLeft = "was not compared"

// unspoken is each binding of a group that its read gave no word of: it was not
// compared there, whatever another package's config holds.
func unspoken(bs []audit.Binding, judged []audit.Judged) []audit.Judged {
	var out []audit.Judged
	for _, b := range bs {
		if !slices.ContainsFunc(judged, func(j audit.Judged) bool { return j.Rule == b.Rule && j.Tool == b.Tool && j.Key == b.Key }) {
			out = append(out, audit.Judged{Rule: b.Rule, Tool: b.Tool, Key: b.Key, Why: whyUncompared})
		}
	}
	return out
}
