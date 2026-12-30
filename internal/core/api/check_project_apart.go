package coreapi

// A key that rules apart state two ways has no one value for every folder: each
// folder is held to the statement of the rule it follows.

import (
	"context"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// apartSides are the entries of one tool and its release preset as each side of
// those stated apart has it: presets[0] is side 1's.
type apartSides struct {
	entries []link.Entry
	presets []map[string][]byte
}

// build builds the preset of each side of entries over presets, the release's
// files, as the release builds its own. Plugins are closed before a folder is
// judged, so every side is built here.
func (a *apartSides) build(ctx context.Context, entries []link.Entry, presets map[string][]byte,
	completed func([]link.Entry) (map[string][]byte, error),
) error {
	last := 0
	for _, e := range entries {
		last = max(last, e.Side)
	}
	for side := 1; side <= last; side++ {
		of := slices.Clone(entries)
		for i := range of {
			of[i].Stands = of[i].Side == side
		}
		built, err := completed(of)
		if err != nil {
			return err
		}
		all := maps.Clone(presets)
		maps.Copy(all, built)
		a.presets = append(a.presets, all)
	}
	a.entries = entries
	return nil
}

// followed is, for each key at target that is stated apart and that the rules of
// bindings follow on one side alone, that side. A folder that follows two is
// held to neither, as its build writes neither.
func (a *apartSides) followed(book model.Book, tool string, target model.TargetType, bindings []audit.Binding) map[string]int {
	rules := make(map[model.RuleID]model.Rule, len(book.Rules))
	for _, r := range book.Rules {
		rules[r.ID] = r
	}
	apart := slices.DeleteFunc(slices.Clone(a.entries), func(e link.Entry) bool { return e.Side == 0 || e.Binding.Target != target })
	filed := link.ByFiles(func(id model.RuleID) (bool, []string, []string) {
		return slices.ContainsFunc(bindings, func(b audit.Binding) bool { return b.Rule == string(id) && b.Tool == tool }), nil, nil
	}, apart)
	kept, _, _ := clashing(filed, false, rules)
	out := map[string]int{}
	for _, f := range kept {
		out[f.Binding.Key] = f.Side
	}
	return out
}

// asFollowed is want, the release's preset as read, with each key of followed
// as the preset of its side is read by the same plugin.
func (a *apartSides) asFollowed(ctx context.Context, r toolReader, target plugin.Target, followed map[string]int, want toolConfig) (toolConfig, error) {
	for side, presets := range a.presets {
		if want.Uncompared != "" || !slices.Contains(slices.Collect(maps.Values(followed)), side+1) {
			continue
		}
		got, err := r.expected(ctx, target, presets)
		if err != nil || got.Uncompared != "" {
			return got, err
		}
		of := func(e plugin.Entry) bool { return followed[e.Key] == side+1 }
		want.Entries = slices.DeleteFunc(want.Entries, of)
		want.Entries = append(want.Entries, slices.DeleteFunc(got.Entries, func(e plugin.Entry) bool { return !of(e) })...)
	}
	return want, nil
}

// extendingSides builds the sides of a tool that extends from the entries the
// release's preset holds, which no place of the pin reaches.
func (f *placeFill) extendingSides(ctx context.Context, tree port.Tree, held release.Fetched, pl port.Plugin, side releaseSide) error {
	if side.apart == nil || f.unchained != nil {
		return nil
	}
	unnamed, err := newPlaceFill(f.book, nil)
	if err != nil {
		return err
	}
	all, _, err := unnamed.released(f.chain, pl.Manifest())
	if err != nil {
		return err
	}
	return side.apart.build(ctx, all, side.presets, func(es []link.Entry) (map[string][]byte, error) {
		return completedPreset(ctx, tree, held, f.book, pl, es)
	})
}
