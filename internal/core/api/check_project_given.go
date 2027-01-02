package coreapi

// A config is held to a value of the pin's change as the release's preset built
// with it reads back, by the plugin that reads the project's config: a tool's
// defaults and spellings are then the same on both sides. A config a line's
// folders cover is held to a build with the value for the whole project. The
// placed file, which holds every folder's value, is else held to a build with
// the line as it is written. A key that rules apart state two ways is built once
// for each side, as the release's own sides are (apartSides).

import (
	"context"
	"fmt"
	"maps"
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

// changedSides are the values the pin's change gives settings of one tool, and
// the release's preset built with each. A build is by the side of the key it
// holds, 0 for a key that no rules state apart.
type changedSides struct {
	given          givenValues
	whole, written []map[int]map[string][]byte
	// stood is the side of each value's key that the release itself holds.
	stood []int
}

// buildGiven builds the release's preset of pl with each value the pin gives a
// setting of its tool, over side's files. Plugins are closed before a folder is
// judged, so all are built here. A plugin that builds nothing has none, and its
// tool is held to the release's values.
func (f *placeFill) buildGiven(ctx context.Context, tree port.Tree, held release.Fetched, pl port.Plugin, side releaseSide) {
	m := pl.Manifest()
	of := slices.DeleteFunc(slices.Clone(f.given), func(v givenValue) bool { return v.tool != m.Tool })
	if len(of) == 0 || !slices.Contains(m.Provides, plugin.OpBuild) || f.unchained != nil && !m.Extends {
		return
	}
	all, _, err := f.released(f.chain, m)
	if err != nil {
		f.uncompared(m, side.presets, side.unlisted, err)
		return
	}
	build := func(entries []link.Entry, line project.Changed) (map[string][]byte, error) {
		req, err := completedRequest(tree, held, f.book, pl, entries)
		if err == nil {
			// the line is given as a build of the project is given it
			req.Changed, err = changedRows([]project.Changed{line}, "", m.Tool, req.Packages)
		}
		var built map[string][]byte
		if err == nil {
			built, err = builtPreset(ctx, toldBound(pl, f.book), req)
		}
		files := maps.Clone(side.presets)
		maps.Copy(files, built)
		return files, err
	}
	out := &changedSides{given: of}
	for _, v := range of {
		line := v.line
		line.Line.In = nil
		sides, stood := statedSides(all, v.key)
		whole, written := map[int]map[string][]byte{}, map[int]map[string][]byte{}
		for _, n := range sides {
			entries := standing(all, v.key, n)
			var err error
			whole[n], err = build(entries, line)
			written[n] = whole[n]
			if err == nil && len(v.folders) > 0 {
				written[n], err = build(entries, v.line)
			}
			if err != nil {
				f.uncompared(m, side.presets, side.unlisted, err)
				return
			}
		}
		out.whole, out.written, out.stood = append(out.whole, whole), append(out.written, written), append(out.stood, stood)
	}
	f.changed[m.Tool] = out
}

// statedSides are the sides key is stated on in entries, 0 alone where no rules
// state it apart, and the one of them the release holds, 0 where it holds none.
func statedSides(entries []link.Entry, key string) (sides []int, stood int) {
	for _, e := range entries {
		if e.Binding.Key != key || e.Side == 0 {
			continue
		}
		if !slices.Contains(sides, e.Side) {
			sides = append(sides, e.Side)
		}
		if e.Stands {
			stood = e.Side
		}
	}
	if len(sides) == 0 {
		return []int{0}, 0
	}
	return sides, stood
}

// standing is entries with side's statement of key alone standing, as
// apartSides.build has it; entries themselves for side 0.
func standing(entries []link.Entry, key string, side int) []link.Entry {
	if side == 0 {
		return entries
	}
	out := slices.Clone(entries)
	for i := range out {
		if out[i].Binding.Key == key {
			out[i].Stands = out[i].Side == side
		}
	}
	return out
}

// configAt is a config that is compared: its target, its folder, whether it is
// the placed file, and the side the folder follows of each key stated apart.
type configAt struct {
	target   plugin.Target
	folder   string
	placed   bool
	followed map[string]int
}

// asGiven is want, the release's preset of a tool as read, with each setting
// the pin gives a value as the preset built with it reads back: for a config of
// folder that the line covers, and for the placed file. A key that its build doesn't read
// back is not judged (Unbuilt), and the others are held as without the line.
func (c *changedSides) asGiven(ctx context.Context, r toolReader, at configAt, want toolConfig) (toolConfig, error) {
	if c == nil {
		return want, nil
	}
	for i, v := range c.given {
		builds := c.sideOf(i, at.folder, at.placed)
		if builds == nil {
			continue
		}
		of := func(e plugin.Entry) bool { return e.Key == v.key }
		// a setting the release's side doesn't hold here is not held by a line
		if want.Uncompared != "" || !slices.ContainsFunc(want.Entries, of) {
			continue
		}
		side, ok := at.followed[v.key]
		if !ok {
			side = c.stood[i]
		}
		got, err := r.expected(ctx, at.target, builds[side])
		if err != nil || got.Uncompared != "" {
			return got, err
		}
		read := slices.DeleteFunc(got.Entries, func(e plugin.Entry) bool { return !of(e) })
		if len(read) == 0 {
			if want.Unbuilt == nil {
				want.Unbuilt = map[string]string{}
			}
			want.Unbuilt[v.key] = fmt.Sprintf("the pin's value for %s could not be built", v.key)
			continue
		}
		want.Entries = append(slices.DeleteFunc(slices.Clone(want.Entries), of), read...)
	}
	return want, nil
}

// sideOf is the build a config of folder is held to for the ith value, none
// where the value's line says nothing of it. The placed file holds every
// folder's value, so it is held to the line as written.
func (c *changedSides) sideOf(i int, folder string, placed bool) map[int]map[string][]byte {
	switch {
	case covers(c.given[i].folders, folder):
		return c.whole[i]
	case placed:
		return c.written[i]
	}
	return nil
}

// placedFirst says whether the first file of a config is one of placed.
func placedFirst(placed, files []string) bool {
	return len(files) > 0 && slices.Contains(placed, files[0])
}

// judging is what holds the configs gragas reads itself to book, and what
// closes its plugins. Where the pin gives values, sc also weighs and holds each
// folder to book with them.
func (sc *scoped) judging(ctx context.Context, book model.Book, plugins AuditPlugins, show func(string) string, followed func(model.RuleID) bool) (audit.Against, func() error) {
	judgeBy, done := againstBooks(ctx, book, plugins, show, followed)
	if given := sc.by.given; len(given) > 0 {
		sc.judges = func(folder string) (audit.Weigh, audit.Against) {
			changed := given.book(book, folder)
			return weigh(changed, show, followed), judgeBy(changed)
		}
	}
	return judgeBy(book), done
}

// judgedAt is in as a config of folder is judged.
func (sc scoped) judgedAt(in audit.Input, folder string) audit.Input {
	if sc.judges != nil {
		in.Weigh, in.Against = sc.judges(folder)
	}
	return in
}

// builtOf is bound without the keys of unbuilt, each of those said unchecked
// for its rules and judged so.
func builtOf(tool string, bound []boundEntry, unbuilt map[string]string) (built []boundEntry, unchecked []string, judged []audit.Judged) {
	for _, b := range bound {
		why, not := unbuilt[b.Key]
		if !not {
			built = append(built, b)
			continue
		}
		rules := make([]string, len(b.Rules))
		for i, r := range b.Rules {
			rules[i] = string(r)
		}
		unchecked = append(unchecked, strings.Join(rules, ", ")+": "+why)
		judged = append(judged, judgedOf(tool, b.Key, b.Rules, whyUncompared)...)
	}
	return built, unchecked, judged
}
