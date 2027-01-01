package coreapi

// A config is held to a value of the pin's change as the release's preset built
// with it reads back, by the plugin that reads the project's config: a tool's
// defaults and spellings are then the same on both sides. A config a line's
// folders cover is held to a build with the value for the whole project. The
// placed file, which holds every folder's value, is else held to a build with
// the line as it is written.

import (
	"context"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// changedSides are the values the pin's change gives settings of one tool, and
// the release's preset built with each.
type changedSides struct {
	given          givenValues
	whole, written []map[string][]byte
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
	build := func(line project.Changed) (map[string][]byte, error) {
		req, err := completedRequest(tree, held, f.book, pl, all)
		if err == nil {
			// the line is given as a build of the project is given it
			req.Changed, err = changedRows([]project.Changed{line}, "", m.Tool, req.Packages)
		}
		var built map[string][]byte
		if err == nil {
			built, err = builtPreset(ctx, pl, req)
		}
		files := maps.Clone(side.presets)
		maps.Copy(files, built)
		return files, err
	}
	out := &changedSides{given: of}
	for _, v := range of {
		line := v.line
		line.Line.In = nil
		whole, err := build(line)
		written := whole
		if err == nil && len(v.folders) > 0 {
			written, err = build(v.line)
		}
		if err != nil {
			f.uncompared(m, side.presets, side.unlisted, err)
			return
		}
		out.whole, out.written = append(out.whole, whole), append(out.written, written)
	}
	f.changed[m.Tool] = out
}

// asGiven is want, the release's preset of a tool as read, with each setting
// the pin gives a value as the preset built with it reads back: for a config of
// folder that the line covers, and for the placed file.
func (c *changedSides) asGiven(ctx context.Context, r toolReader, target plugin.Target, folder string, placed bool, want toolConfig) (toolConfig, error) {
	if c == nil {
		return want, nil
	}
	for i, v := range c.given {
		presets := c.sideOf(i, folder, placed)
		if presets == nil {
			continue
		}
		of := func(e plugin.Entry) bool { return e.Key == v.key }
		// a setting the release's side doesn't hold here is not held by a line
		if want.Uncompared != "" || !slices.ContainsFunc(want.Entries, of) {
			continue
		}
		got, err := r.expected(ctx, target, presets)
		if err != nil || got.Uncompared != "" {
			return got, err
		}
		read := slices.DeleteFunc(got.Entries, func(e plugin.Entry) bool { return !of(e) })
		want.Entries = append(slices.DeleteFunc(slices.Clone(want.Entries), of), read...)
	}
	return want, nil
}

// sideOf is the build a config of folder is held to for the ith value, none
// where the value's line says nothing of it. The placed file holds every
// folder's value, so it is held to the line as written.
func (c *changedSides) sideOf(i int, folder string, placed bool) map[string][]byte {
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
