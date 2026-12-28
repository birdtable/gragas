package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// dropUnjudged takes from want, the release's preset, and from got the options
// of the entries of at that only rules judged in no package bring: the build
// of this project writes none of them.
func (p pluginTools) dropUnjudged(tool string, at []boundEntry, want, got *toolConfig) {
	if p.judged == nil {
		return
	}
	whole := boundIn(p.book, func(_ model.Rule, bd model.Binding) bool { return bd.Tool == tool })
	byTarget := slices.Contains(p.book.Identity.HandWrittenPresets, tool)
	want.Entries, got.Entries = slices.Clone(want.Entries), slices.Clone(got.Entries)
	for _, b := range at {
		all := boundEntry{Tool: tool, HeldEntry: link.HeldEntry{Key: b.Key}}
		for _, w := range whole {
			if w.Key == b.Key && (!byTarget || w.Target == b.Target) {
				all.options = append(all.options, w.options...)
			}
		}
		drop, _ := waivedOnly(all, func(rule, _ string) (string, bool) { return "", !p.judged(model.RuleID(rule)) })
		dropOptions(want.Entries, b.Key, drop)
		dropOptions(got.Entries, b.Key, drop)
	}
}

// addNew is all and each of more it does not hold.
func addNew[T comparable](all, more []T) []T {
	for _, m := range more {
		if !slices.Contains(all, m) {
			all = append(all, m)
		}
	}
	return all
}
