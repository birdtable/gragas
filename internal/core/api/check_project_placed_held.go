package coreapi

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// placedByTool are the files gragas placed in the project of l, by their tool,
// each a path of the root, in the order of the lock's list.
func placedByTool(l project.Loaded) map[string][]string {
	out := map[string][]string{}
	for _, f := range l.Records.Lock.PlacedFiles() {
		if tool := project.PlacedTool(f.Path); tool != "" {
			out[tool] = append(out[tool], path.Join(l.Folder, f.Path))
		}
	}
	return out
}

// saysHeld is whether the plugin of m can say which placed files the config of
// this project holds, so that a place filled into them reaches the tool.
func (f *placeFill) saysHeld(m plugin.Tool) bool {
	return slices.Contains(m.Needs, plugin.FeaturePlacedHeld) && len(f.placed[m.Tool]) > 0
}

// heldOnly marks each binding of entries that fills from a place as held only
// by a config that holds every placed file of tool.
func (f *placeFill) heldOnly(tool string, entries []link.Entry) {
	for _, e := range entries {
		for _, b := range e.Bound {
			if b.Binding.Fills != nil {
				f.onlyHeld[waitingBinding{string(b.Rule), tool, b.Binding.Key}] = true
			}
		}
	}
}

// bareSide is side with no place filled: its presets as the release holds
// them, and the sides of what it holds apart. It is taken before side is
// completed.
func (f *placeFill) bareSide(ctx context.Context, tree port.Tree, held release.Fetched, pl port.Plugin, side releaseSide) releaseSide {
	out := releaseSide{presets: maps.Clone(side.presets), unlisted: maps.Clone(side.unlisted)}
	if side.apart != nil {
		out.apart = &apartSides{}
	}
	if err := f.extendingSides(ctx, tree, held, pl, out); err != nil {
		f.uncompared(pl.Manifest(), out.presets, out.unlisted, err)
	}
	return out
}

// placedUnder is placed as the request's config names files, for a read in the
// folder dir whose config keeps the folder keep: nil where one of them lies
// outside dir and so has no such name.
func placedUnder(placed []string, dir, keep string) []string {
	var out []string
	for _, at := range placed {
		if dir != "" {
			var in bool
			if at, in = strings.CutPrefix(at, dir+"/"); !in {
				return nil
			}
		}
		out = append(out, path.Join(keep, at))
	}
	return out
}

// heldOfRoot is held, names of the request, as the paths of the root in placed
// that sent was made from.
func heldOfRoot(placed, sent, held []string) []string {
	var out []string
	for _, h := range held {
		out = append(out, placed[slices.Index(sent, h)])
	}
	return out
}

// holding is at, the entries bound at target in g, without the rules that a
// place reaches only through the tool's placed files, where the config read at
// file does not hold them all in their order: each such rule is said in res,
// once, with the first file that is missing or out of order, and without is
// true. A config that was not read, or that is not there, is said by its own
// row.
func (p pluginTools) holding(res *audit.Result, g configGroup, tool string, target model.TargetType, at []boundEntry, got toolConfig) (held []boundEntry, without bool) {
	placed := p.placed[tool]
	if slices.Equal(got.Held, placed) || got.Uncompared != "" || got.Missing != "" {
		return at, false
	}
	file := g.dir
	if len(got.Files) > 0 {
		file = got.Files[0]
	}
	why := notHeldWhy(tool, file, placed, got.Held)
	rules := func(only bool) []boundEntry {
		out := boundIn(p.book, func(rule model.Rule, bd model.Binding) bool {
			return p.judges(g, rule.ID, bd) && p.onlyHeld[waitingBinding{string(rule.ID), bd.Tool, bd.Key}] == only
		})
		return slices.DeleteFunc(out, func(b boundEntry) bool { return b.Tool != tool || b.Target != target })
	}
	for _, b := range rules(true) {
		for _, rule := range b.Rules {
			row := audit.NotChecked{Tool: tool, Why: string(rule) + " isn't held: " + why}
			if !slices.ContainsFunc(res.NotChecked, func(n audit.NotChecked) bool { return n.Why == row.Why }) {
				res.NotChecked = append(res.NotChecked, row)
			}
		}
	}
	return rules(false), true
}

// notHeldWhy says which file of placed keeps the config at file of tool from
// holding them all, in their order.
func notHeldWhy(tool, file string, placed, held []string) string {
	for i, at := range placed {
		switch {
		case !slices.Contains(held, at):
			return file + " of " + tool + " does not hold the placed " + at
		case i >= len(held) || held[i] != at:
			return file + " of " + tool + " holds the placed " + at + " out of order"
		}
	}
	return file + " of " + tool + " does not hold the placed files as they are"
}

// onlyHeldRows are the rules of m that explain cannot judge as check does: it
// reads no config for them.
func onlyHeldRows(only map[waitingBinding]bool, out map[waitingBinding]string) {
	for w := range only {
		out[w] = "gragas check judges it only where the config holds the placed files of " + w.tool
	}
}
