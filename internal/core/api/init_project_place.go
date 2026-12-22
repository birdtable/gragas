package coreapi

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// initPlan is what a project init writes for the release got, and its plan:
// the files the release places, with the project's own settings merged in, the
// pin and the state file, and the lock last, which holds each placed file by
// its digest. own is what is at the files init
// writes itself. A project init already set up is planned only for a placed
// file that is gone, and otherwise for nothing. o says where the project is and
// what a refusal of a placed file says to type after.
func initPlan(ctx context.Context, o ownSettings, f ProjectInit, got pinnedRelease, own []model.Input) ([]model.Target, model.Plan, error) {
	made, err := projectOwn(f)
	if err != nil {
		return nil, model.Plan{}, err
	}
	// The pin and the state file come first: a folder that follows another
	// release is refused as that, not for the files that release placed.
	if _, err := heldAlready(own, made); err != nil {
		return nil, model.Plan{}, err
	}
	files, err := placesOf(o.tree, got)
	if err != nil {
		return nil, model.Plan{}, err
	}
	locked := lockedTools(o.tree, o.root)
	if files, err = o.into(ctx, files, locked); err != nil {
		return nil, model.Plan{}, err
	}
	placed, inputs, err := placing(o.tree, o.root, "", files, locked, o.again)
	if err != nil {
		return nil, model.Plan{}, err
	}
	targets, pl, err := projectPlan(f, got.held, made, placed)
	if err != nil {
		return nil, model.Plan{}, err
	}
	pl.Inputs = slices.Concat(own, inputs)
	pl.Sections = append(pl.Sections, summarySection(f, releaseBook(got)))
	same, err := heldAlready(own, targets)
	if err != nil {
		return nil, model.Plan{}, err
	}
	if same {
		// only what is gone is written, and with nothing gone the run ends
		// done and writes no yes
		pl.Delta.Changes, pl.Sections = placed.Changes, placedSection(placed)
		targets = placed.Targets
	}
	return targets, pl, nil
}

// lockedTools is the tool files of the lock in the root, none when there is no
// lock or it does not read: heldAlready then refuses it by name.
func lockedTools(tree port.Tree, root model.Root) []model.LockFile {
	b, err := tree.Read(root, projectLockPath)
	if err != nil {
		return nil
	}
	lock, err := project.ReadLockRecord(projectLockPath, b)
	if err != nil {
		return nil
	}
	return lock.Tools
}

// placedSection is the plan's section on the files the release places, none
// when nothing becomes of them.
func placedSection(placed project.Placing) []model.Section {
	if len(placed.Lines) == 0 {
		return nil
	}
	return []model.Section{{Title: "files the release places", Lines: placed.Lines}}
}
