package coreapi

// What an upgrade leaves waiting (spec S39, S40): the entries of the two
// releases, read as the builds of the project would have them, and the rows of
// the next lock made from how they differ.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// heldRules are the rows of the next lock: those that stand, where the release
// stays, else what the move from from to the release of in makes of them over
// the tools of files. Both releases are read and ranked by the plugins own
// opens, the next release's; where one of those waits for its yes none is
// opened, and the rows stand in a plan that can't be applied.
func (w *upgradeWrite) heldRules(ctx context.Context, own ownSettings, from, to pinnedRelease, in projectBooked, files toPlace) (_ []model.LockWait, err error) {
	r := w.r
	// a switch applies the whole of the rulebook it moves to under its own yes
	// (S28): nothing waits after it, and no row of the rulebook left stands
	if r.word == switchWord {
		return nil, nil
	}
	if to.pin.version == r.lock.ReleaseVersion() || own.release != nil && len(own.release.open) > 0 {
		return r.lock.Waits, nil
	}
	renamed := map[model.RuleID]model.RuleID{}
	for _, d := range release.Diff(rulesAlone(from.book.Rules), rulesAlone(in.book.Rules), nil).Rules {
		if d.Was != "" {
			renamed[d.Was] = d.ID
		}
	}
	// a place the pin names that the old release does not declare filled
	// nothing there
	pinned := r.l.Pin.Places
	if _, unfit := newPlaceFill(from.book, pinned); unfit != nil {
		pinned = nil
	}
	read := settingsRead{plugins: own.plugins, root: own.at, tools: files.tools(), targets: files.targets,
		leftOut: in.leftOut, renamed: renamed}
	// what a line of take names is by the release's own tags, so each release
	// leaves out its own
	read.leftOut = pinLeftOut(from.book, r.l.Folder, r.l.Pin.Take, r.l.Pin.Skips, w.by.On)
	// an own rule belongs to no version, so it never waits and no row holds
	// what one says: both releases are read without them
	in.book.Rules = releaseRules(in.book.Rules)
	was, err := read.of(ctx, projectBooked{book: from.book, pinned: pinned, units: in.units})
	if err != nil {
		return nil, own.unopened(fmt.Errorf("the release the lock holds: %w", err))
	}
	read.renamed, read.leftOut = nil, in.leftOut
	now, err := read.of(ctx, in)
	if err != nil {
		return nil, own.unopened(err)
	}
	standing := renamedRows(refilled(r.lock.Waits, in.book, in.pinned), renamed)
	ranks := newRankers(own.plugins, own.at).reading(in.book.Identity)
	defer func() { err = errors.Join(err, ranks.close()) }()
	rank := ranks.of(ctx)
	order := func(e project.WaitEntry, held, next model.LockSetting) (looser, changed bool) {
		as := func(s model.LockSetting) model.Binding {
			return model.Binding{Tool: e.Tool, Target: e.Target, Key: e.Key, Severity: s.Severity, Value: s.Value, Options: s.Options}
		}
		// Tighten tells only of a next that is the same or tighter, so each
		// direction is asked, and a pair neither can tell of is changed
		tighter := func(from, to model.LockSetting) bool {
			same, against := link.Tighten(rank(e.Tool), as(from), as(to))
			return !same && against == nil
		}
		looser = tighter(next, held)
		return looser, !looser && !tighter(held, next)
	}
	out := project.NextWaits(standing, was, now, order, w.by.On)
	if ranks.err != nil {
		return nil, own.unopened(ranks.err)
	}
	return out, nil
}

// releaseRules are rules without the project's own.
func releaseRules(rules []model.Rule) []model.Rule {
	return slices.DeleteFunc(slices.Clone(rules), func(r model.Rule) bool { return r.Own })
}

// renamedRows are waits, each under the id its rule has after a move.
func renamedRows(waits []model.LockWait, renamed map[model.RuleID]model.RuleID) []model.LockWait {
	out := slices.Clone(waits)
	for i := range out {
		if id, ok := renamed[out[i].Rule]; ok {
			out[i].Rule = id
		}
	}
	return out
}

// settingsRead is how the entries of a release are read for the rows that
// wait: by the tools the project's files are built for, without the rules the
// pin leaves out of the whole project, each under the id it has after the move.
type settingsRead struct {
	plugins port.Plugins
	root    model.Root
	tools   []string
	targets map[string][]plugin.Target
	leftOut []plugin.RuleLeftOut
	renamed map[model.RuleID]model.RuleID
}

func (s settingsRead) of(ctx context.Context, booked projectBooked) (map[project.WaitEntry]model.LockSetting, error) {
	out := map[project.WaitEntry]model.LockSetting{}
	for _, tool := range s.tools {
		entries, _, err := completedWith(ctx, s.plugins, s.root, booked, plugin.Tool{Tool: tool, Targets: s.targets[tool]})
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			b, fills := e.Binding, filledOf(booked.book, e)
			for _, id := range e.Rules {
				if slices.ContainsFunc(s.leftOut, func(l plugin.RuleLeftOut) bool { return l.Rule == string(id) && len(l.Folders) == 0 }) {
					continue
				}
				if as, ok := s.renamed[id]; ok {
					id = as
				}
				out[project.WaitEntry{Rule: id, Tool: tool, Target: b.Target, Key: b.Key}] = model.LockSetting{Severity: b.Severity, Value: b.Value, Options: b.Options, Filled: fills}
			}
		}
	}
	return out, nil
}

// waitsTitle heads the rules the plan leaves waiting.
const waitsTitle = "Rules that wait"

// waitSections are the rows of the next lock as the plan says them, none where
// nothing waits.
func waitSections(waits []model.LockWait, say func(string) string) []model.Section {
	if len(waits) == 0 {
		return nil
	}
	out := model.Section{Title: waitsTitle}
	for _, w := range waits {
		out.Lines = append(out.Lines, say(project.WaitLine(w)))
	}
	out.Lines = append(out.Lines, "none of these changes a build result until gragas raise takes it")
	return []model.Section{out}
}
