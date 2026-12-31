package coreapi

// gragas preset in a project: the files the release its lock names places
// there (spec S42), as the releases cache holds that release, written again
// where one is gone or is not the release's. The settings a project keeps of its
// own are merged in by the tool's plugin, and with none no plugin is opened.
// Nothing is fetched, and the pin stays as it is.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectPlaces is a project at the release its lock names, and the files that
// release places in it.
type projectPlaces struct {
	// raised are the rows of the lock gragas raise takes out of it.
	raised []model.LockWait
	// pinWas is the bytes of the pin that is there.
	pinWas []byte
	l      project.Loaded
	lock   string // the lock's path, from the root
	files  toPlace
	// inputs are the pin and the lock, digested before anything was read by
	// them, so a change to either after that refuses the write.
	inputs []model.Input
	// book is the release's, was the places the pin names and named those init
	// --places writes, nil for preset.
	book       model.Book
	was, named map[string]any
	// tracked is the project's tracked files, for init --places to count.
	tracked []string
	// weaker is what a plan names the project's weaker lines from.
	weaker weakerLines
}

// readProjectPlaces reads the project at start and what the release its lock
// names places in it. A refusal of the project's own settings is said as say has
// its words.
func readProjectPlaces(ctx context.Context, p port.Ports, of PlacesAsk, say func(string) string) (projectPlaces, error) {
	start, pinFile, ask, named := of.Start, of.PinFile, of.Project, of.Named
	if err := ctx.Err(); err != nil {
		return projectPlaces{}, err
	}
	at, err := loadPin(p, ask.NamesFile, start, pinFile)
	if err != nil {
		return projectPlaces{}, projectNotReady(err)
	}
	out := projectPlaces{lock: path.Join(at.Folder, ask.Files.Lock)}
	if at.Pin.Version == "" {
		return projectPlaces{}, &model.PresetStop{Word: model.NotReady, Why: at.PinPath + " names a folder, and only a release places a file in a project", Next: "gragas status"}
	}
	if out.inputs, err = namedInputs(p.Tree, at.Root, at.PinPath, out.lock); err != nil {
		return projectPlaces{}, err
	}
	// a pin that does not read again is written anew, and the digest guards it
	out.pinWas = pinBytes(p.Tree, at.Root, at.PinPath)
	out.l, err = loadAtLock(ctx, p, start, pinFile, ask)
	if hint, refused := copyHint(err); refused {
		return projectPlaces{}, &model.PresetStop{Word: model.Refused, Why: Reason(err), Next: hint, Cause: err}
	}
	if err != nil {
		return projectPlaces{}, err
	}
	held, err := heldPlaces(out.l.Records.Lock, out.lock)
	if err != nil {
		return projectPlaces{}, err
	}
	got, err := heldToPlace(ctx, p, out.l, ask)
	if err != nil {
		return projectPlaces{}, err
	}
	// what the project is about to name stands for what the pin names
	out.book, out.was, out.named = got.book, out.l.Pin.Places, named
	if out.raised, err = raise(out.l.Records.Lock, got.book, of.raise); err != nil {
		return projectPlaces{}, err
	}
	if named != nil {
		out.l.Pin.Places = named
		if files, known := filesUnder(trackedFiles(ctx, out.l.Root, ask.OpenHistory), out.l.Folder); known {
			out.tracked = append([]string{}, files...)
		}
	}
	if of.tags != nil {
		out.l.Pin.Tags = of.tags
	}
	pin := out.l.Pin
	unfit := func(err error) error {
		return &model.PresetStop{Word: model.Refused, Why: fmt.Sprintf("release %s of %s: %v", pin.Version, pin.Rulebook, err),
			Next: "ask the maintainer of " + pin.Rulebook + " to mend release " + pin.Version, Advice: true, Cause: err}
	}
	if out.files, err = placesOf(p.Tree, got, pin.Parts(), placedProject{root: out.l.Root, folder: out.l.Folder}); err != nil {
		return projectPlaces{}, unfit(err)
	}
	if len(out.files.tools()) == 0 && !held && named == nil && of.tags == nil && of.seen == nil {
		return projectPlaces{}, &model.PresetStop{Word: model.NotReady, Why: "release " + pin.Version + " of " + pin.Rulebook + " places no file in a project, so there is none to write or to compare", Next: "gragas status"}
	}
	out.files.fresh = ask.Fresh
	own := ask.own(p.Tree, out.l.Root, out.l.Folder, placeWords{again: presetLine, say: say})
	own.keep, own.rooted = of.keep, of.rooted
	in, err := bookedAt(ctx, p, out.l, ask, got, projectBooked{pinned: pin.Places, held: out.l.Records.Lock.Tools})
	if err != nil {
		return projectPlaces{}, err
	}
	if out.files, err = own.built(ctx, out.files, in); err != nil {
		// a release file changed since its list was held, whichever read finds it
		if _, changed := errors.AsType[*release.Refused](err); changed {
			err = unfit(err)
		}
		return projectPlaces{}, err
	}
	out.l.Packages = in.packages
	// the project's lines are read with its own rules among the release's
	owned := got
	owned.book = in.book
	out.weaker = weakerLines{own: own, l: out.l, got: owned, from: out.files, in: in.units}
	return out, nil
}

// ProjectPresetCheck compares each file the release of the lock places with
// the one the project has, and writes nothing. The version is that release's.
// What is no plain file differs, and the report says why. A file the lock
// holds that the release places no more is named too. A names list that cannot
// be read ends it not ready before the project is read.
func ProjectPresetCheck(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (PresetReport, string, error) {
	mask, err := planWords(p.Owned, ask.NamesFile)
	if err != nil {
		return PresetReport{}, "", err
	}
	r, err := readProjectPlaces(ctx, p, PlacesAsk{Start: start, PinFile: pinFile, Project: ask}, mask)
	if err != nil {
		return PresetReport{}, "", presetStop(err)
	}
	version := r.l.Pin.Version
	rep := PresetReport{Files: []PresetFileState{}}
	for _, f := range slices.Concat(r.files.files, r.files.shown) {
		shown := path.Join(r.l.Folder, f.Path())
		one, first := PresetFileState{Path: shown, Tool: f.Tool, State: PresetSame}, project.Said(nil)
		have, there, why, err := readPlaced(p.Tree, r.l.Root, shown)
		switch {
		case err != nil:
			return PresetReport{}, "", err
		case why != "":
			one.State, first = PresetDiffers, inWords("it "+why)
		case !there:
			one.State, first = PresetDiffers, inWords("it is not there")
		case !bytes.Equal(project.OneLineEnd(have), project.OneLineEnd(f.Data)):
			one.State, first = PresetDiffers, firstDifference(project.OneLineEnd(have), project.OneLineEnd(f.Data), ofRelease(version, " has"))
		}
		rep.add(one, first)
	}
	gone, err := r.dropped(p.Tree)
	if err != nil {
		return PresetReport{}, "", err
	}
	rep.join(gone)
	return rep, version, nil
}

// ofRelease is the release at version, then what is said of it.
func ofRelease(version, after string) project.Said {
	return func(say func(string) string) string { return "release " + say(version) + after }
}

// dropped is each placed file the lock holds and its release places no more,
// with what preset --apply does to it.
func (r projectPlaces) dropped(tree port.Tree) (PresetReport, error) {
	var out PresetReport
	for _, h := range r.l.Records.Lock.Tools {
		if !project.Placed(h.Path) && r.files.roots[h.Path] == "" || slices.ContainsFunc(r.files.all(), func(f project.PlaceFile) bool { return f.Path() == h.Path }) {
			continue
		}
		shown := path.Join(r.l.Folder, h.Path)
		have, there, why, err := readPlaced(tree, r.l.Root, shown)
		if err != nil {
			return PresetReport{}, err
		}
		says, tool := " places it no more", project.PlacedTool(h.Path)
		if tool == "" {
			tool = r.files.roots[h.Path]
		}
		switch {
		case r.files.unused[tool]:
			says = " places it only for parts this project has none of"
		case r.files.off[tool]:
			says = " places none here, since nothing of its tool is on"
		}
		switch {
		case why != "":
			says += ", and it " + why + ", so gragas preset --apply refuses it"
		case !there:
			says += " and it is not there, so gragas preset --apply takes it out of the lock"
		case !project.AsPlaced(have, h.Digest):
			says += ", and it was changed after it was placed, so gragas preset --apply refuses it"
		default:
			says += ", so gragas preset --apply takes it away"
		}
		out.add(PresetFileState{Path: shown, Tool: tool, State: PresetDropped}, ofRelease(r.l.Pin.Version, says))
	}
	return out, nil
}

// PresetProject is the change that places the files of the lock's release in
// the project, with the digest of each in the lock, which is written last. A
// file someone changed or wrote is refused by name, and nothing is written. Its
// yes is one line of the project's history, the run's last step. A names list
// that cannot be read ends it before a plan.
func PresetProject(ctx context.Context, p port.Ports, ask model.ChangeAsk, start, pinFile string, pask ProjectAsk) (*Change, *model.Refusal, error) {
	return projectPlacing(ctx, p, ask, PlacesAsk{Start: start, PinFile: pinFile, Project: pask})
}

// projectPlacing is PresetProject, and with places named the change that writes those
// places into the pin beside the files they make.
func projectPlacing(ctx context.Context, p port.Ports, ask model.ChangeAsk, at PlacesAsk) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, at.Project.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	first, err := readProjectPlaces(ctx, p, at, mask)
	if errors.Is(err, errNothingWaits) {
		if open, unread := openAtPin(ctx, p, ask, at.Project.NamesFile, at.Start, at.PinFile); open != nil || unread != nil {
			return nil, open, unread
		}
	}
	if err != nil {
		return presetRefused(presetStop(err))
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	at.keep = newKeeping(p, first.l.PinPath, mask)
	at.rooted = &rootAsk{folder: first.l.Folder, taken: map[string]bool{}}
	var targets []model.Target
	cur, folder := first, first.l.Folder
	scope := []string{placeScope(folder), first.lock, path.Join(folder, format.ProjectHistoryFile)}
	if at.Named != nil {
		scope = append(scope, first.l.PinPath)
	}
	var notes []string
	var asked []model.WiringLine
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run,
		Scope: scope,
		Plan: func(ctx context.Context) (model.Plan, error) {
			at.rooted.offers = nil
			r, err := readProjectPlaces(ctx, p, at, mask)
			if err != nil {
				return model.Plan{}, err
			}
			cur = r
			var plan model.Plan
			targets, plan, err = r.plan(p.Tree, mask)
			if len(plan.Sections) > 0 {
				notes = saidNotes(project.Placing{Lines: plan.Sections[0].Lines}, r.files.said, mask)
			}
			// a plan that places nothing says no note
			asked = nil
			if len(notes) > 0 {
				asked = askedSaid(mask, r.files.asked)
			}
			if err == nil && r.named != nil {
				targets, plan, err = r.naming(targets, plan, mask)
			}
			plan.Sections = append(plan.Sections, raisedSections(r.raised, mask)...)
			plan.Sections = slices.Concat(plan.Sections, r.weaker.section(ctx), cannotChange(r.files, mask))
			if at.seen != nil {
				at.seen(r)
			}
			plan.Command, plan.Yes = ask.Command, &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: ask.Command}
			return plan, err
		},
		Render: func(model.Delta) ([]model.Target, error) { return targets, nil },
		Record: func(y model.Yes) (model.Target, error) {
			return format.ProjectRecord(p.Tree, p.Schema, first.l.Root, folder, cur.entry())(y)
		},
	}
	ch := NewChange(p, first.l.Root, spec)
	ch.lateScope(func() []string { return rootScope(p.Tree, first.l.Root, folder, projectLockPath) })
	ch.rooted = at.rooted
	ch.ask(at.keep)
	ch.notes = func() []string {
		return slices.Concat(notes, staleAgents(*first.l.Records.Lock, at.keep.added, ask.Line, mask))
	}
	ch.asked = func() []model.WiringLine { return asked }
	return ch, nil, nil
}

// entry is the line of the project's history for what r places: the release its
// lock names, or for gragas raise the rule taken into force.
func (r projectPlaces) entry() format.Entry {
	if len(r.raised) > 0 {
		return format.Entry{Kind: "raise", Entity: "rule:" + string(r.raised[0].Rule)}
	}
	kind := "preset"
	if r.named != nil {
		kind = "init"
	}
	return format.Entry{Kind: kind, Entity: "release:" + r.l.Pin.Rulebook + "@" + r.l.Pin.Version}
}

// plan is what is written of the placed files, and the lock after them when
// what it holds of them changes. Its lines are shown as mask has them.
func (r projectPlaces) plan(tree port.Tree, mask func(string) string) ([]model.Target, model.Plan, error) {
	lock := *r.l.Records.Lock
	placed, inputs, err := placing(tree, r.l.Root, r.l.Folder, r.files, lock.Tools, placeWords{again: presetLine, say: mask})
	if err != nil {
		return nil, model.Plan{}, err
	}
	pl := model.Plan{Inputs: slices.Concat(r.inputs, inputs), Delta: model.Delta{Changes: placed.Changes}, Sections: placedSection(placed, mask)}
	if slices.Equal(placed.Tools, lock.Tools) && len(r.raised) == 0 {
		return placed.Targets, pl, nil
	}
	lock.Tools = slices.Concat([]model.LockFile{}, placed.Tools)
	data, err := project.WriteLockRecord(lock)
	if err != nil {
		return nil, model.Plan{}, fmt.Errorf("preset: the lock: %w", err)
	}
	pl.Delta.Changes = append(slices.Clone(pl.Delta.Changes), model.Change{Entity: "file:" + r.lock, Field: "content", After: lockHolds(r.raised)})
	return append(slices.Clone(placed.Targets), model.Target{Path: r.lock, Before: r.inputs[1].Digest, Data: data}), pl, nil
}
