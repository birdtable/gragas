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
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectPlaces is a project at the release its lock names, and the files that
// release places in it.
type projectPlaces struct {
	l     project.Loaded
	lock  string // the lock's path, from the root
	files toPlace
	// inputs are the pin and the lock, digested before anything was read by
	// them, so a change to either after that refuses the write.
	inputs []model.Input
}

// readProjectPlaces reads the project at start and what the release its lock
// names places in it. A refusal of the project's own settings is said as say has
// its words.
func readProjectPlaces(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk, say func(string) string) (projectPlaces, error) {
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
	for _, f := range []string{at.PinPath, out.lock} {
		in, err := inputOf(p.Tree, at.Root, f)
		if err != nil {
			return projectPlaces{}, err
		}
		out.inputs = append(out.inputs, in)
	}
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
	got, err := heldAtLock(ctx, p, out.l, ask)
	if RefusedRelease(err) {
		return projectPlaces{}, &model.PresetStop{Word: model.Refused, Why: Reason(err), Next: lockedHint(err, out.l), Advice: true, Cause: err}
	}
	if err != nil {
		return projectPlaces{}, err
	}
	pin := out.l.Pin
	if out.files, err = placesOf(p.Tree, got, pin.Parts(), placedProject{root: out.l.Root, folder: out.l.Folder}); err != nil {
		return projectPlaces{}, &model.PresetStop{Word: model.Refused, Why: fmt.Sprintf("release %s of %s: %v", pin.Version, pin.Rulebook, err),
			Next: "ask the maintainer of " + pin.Rulebook + " to mend release " + pin.Version, Advice: true, Cause: err}
	}
	if len(out.files.files) == 0 && !held {
		return projectPlaces{}, &model.PresetStop{Word: model.NotReady, Why: "release " + pin.Version + " of " + pin.Rulebook + " places no file in a project, so there is none to write or to compare", Next: "gragas status"}
	}
	if out.files, err = ask.own(p.Tree, out.l.Root, out.l.Folder, placeWords{presetLine, say}).into(ctx, out.files, out.l.Records.Lock.Tools); err != nil {
		return projectPlaces{}, err
	}
	return out, nil
}

// presetLine is the line a refusal of preset in a project says to type after.
const presetLine = "gragas preset"

// presetStop is err as a run that has no plan yet ends on it: what a plan
// ends refused or not ready on is a stop with that word, its hint advice where
// the error says so.
func presetStop(err error) error {
	if r, ok := errors.AsType[*apply.RefusedError](err); ok {
		return &model.PresetStop{Word: model.Refused, Why: r.Reason, Next: r.Hint, Advice: r.Advice}
	}
	if r, ok := errors.AsType[*apply.NotReadyError](err); ok {
		return &model.PresetStop{Word: model.NotReady, Why: r.Reason, Next: r.Hint, Advice: r.Advice}
	}
	return err
}

// presetRefused is err as the change ends on it before there is a plan: a
// release not fit to place a file is a refusal, and any other error is itself.
func presetRefused(err error) (*Change, *model.Refusal, error) {
	stop, ok := errors.AsType[*model.PresetStop](err)
	if !ok || stop.Cause == nil {
		return nil, nil, err
	}
	r, nerr := model.NewRefusal(stop.Word, stop.Why, nil, stop.Next)
	if nerr != nil {
		return nil, nil, fmt.Errorf("make the refusal: %w", nerr)
	}
	if stop.Advice {
		r = r.AsAdvice()
	}
	return nil, &r, nil
}

// heldPlaces reports whether lock, read from file, holds a placed file, and
// stops where the project has no lock.
func heldPlaces(lock *model.LockRecord, file string) (bool, error) {
	if lock == nil {
		return false, &model.PresetStop{Word: model.NotReady, Why: "the project has no " + file + ", which holds each placed file by its digest", Next: "gragas init"}
	}
	return slices.ContainsFunc(lock.Tools, func(f model.LockFile) bool { return project.Placed(f.Path) }), nil
}

// inputOf is the file at name as a plan's input, with no digest for one that
// is not there.
func inputOf(tree port.Tree, root model.Root, name string) (model.Input, error) {
	data, err := tree.Read(root, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return model.Input{Path: name}, nil
	case err != nil:
		return model.Input{}, fmt.Errorf("%s could not be read: %w", name, err)
	}
	return model.Input{Path: name, Digest: apply.DigestBytes(data)}, nil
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
	r, err := readProjectPlaces(ctx, p, start, pinFile, ask, mask)
	if err != nil {
		return PresetReport{}, "", presetStop(err)
	}
	version := r.l.Pin.Version
	rep := PresetReport{Files: []PresetFileState{}}
	for _, f := range r.files.files {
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
		if !project.Placed(h.Path) || slices.ContainsFunc(r.files.files, func(f project.PlaceFile) bool { return f.Path() == h.Path }) {
			continue
		}
		shown := path.Join(r.l.Folder, h.Path)
		have, there, why, err := readPlaced(tree, r.l.Root, shown)
		if err != nil {
			return PresetReport{}, err
		}
		says, tool := " places it no more", path.Base(path.Dir(h.Path))
		if r.files.unused[tool] {
			says = " places it only for parts this project has none of"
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
	mask, err := planWords(p.Owned, pask.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	first, err := readProjectPlaces(ctx, p, start, pinFile, pask, mask)
	if err != nil {
		return presetRefused(presetStop(err))
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	var targets []model.Target
	folder, pin := first.l.Folder, first.l.Pin
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run,
		Scope: []string{placeScope(folder), first.lock, path.Join(folder, format.ProjectHistoryFile)},
		Plan: func(ctx context.Context) (model.Plan, error) {
			r, err := readProjectPlaces(ctx, p, start, pinFile, pask, mask)
			if err != nil {
				return model.Plan{}, err
			}
			var plan model.Plan
			targets, plan, err = r.plan(p.Tree, mask)
			plan.Command, plan.Yes = ask.Command, &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: ask.Command}
			return plan, err
		},
		Render: func(model.Delta) ([]model.Target, error) { return targets, nil },
		Record: format.ProjectRecord(p.Tree, p.Schema, first.l.Root, folder, format.Entry{Kind: "preset", Entity: "release:" + pin.Rulebook + "@" + pin.Version}),
	}
	return NewChange(p, first.l.Root, spec), nil, nil
}

// plan is what is written of the placed files, and the lock after them when
// what it holds of them changes. Its lines are shown as mask has them.
func (r projectPlaces) plan(tree port.Tree, mask func(string) string) ([]model.Target, model.Plan, error) {
	lock := *r.l.Records.Lock
	placed, inputs, err := placing(tree, r.l.Root, r.l.Folder, r.files, lock.Tools, placeWords{presetLine, mask})
	if err != nil {
		return nil, model.Plan{}, err
	}
	pl := model.Plan{Inputs: slices.Concat(r.inputs, inputs), Delta: model.Delta{Changes: placed.Changes}, Sections: placedSection(placed)}
	for i, s := range pl.Sections {
		pl.Sections[i].Shown = &model.Section{Title: s.Title, Lines: placed.LinesSaid(mask)}
	}
	if slices.Equal(placed.Tools, lock.Tools) {
		return placed.Targets, pl, nil
	}
	lock.Tools = slices.Concat([]model.LockFile{}, placed.Tools)
	data, err := project.WriteLockRecord(lock)
	if err != nil {
		return nil, model.Plan{}, fmt.Errorf("preset: the lock: %w", err)
	}
	pl.Delta.Changes = append(slices.Clone(pl.Delta.Changes), model.Change{Entity: "file:" + r.lock, Field: "content", After: "the digest of each file placed"})
	return append(slices.Clone(placed.Targets), model.Target{Path: r.lock, Before: r.inputs[1].Digest, Data: data}), pl, nil
}
