package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// namedInputs are the files of names at root as a plan's inputs.
func namedInputs(tree port.Tree, root model.Root, names ...string) ([]model.Input, error) {
	var out []model.Input
	for _, f := range names {
		in, err := inputOf(tree, root, f)
		if err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, nil
}

// heldToPlace is the release l's lock names, held: one not fit to hold stops
// preset.
func heldToPlace(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (pinnedRelease, error) {
	got, err := heldAtLock(ctx, p, l, ask)
	if RefusedRelease(err) {
		return got, &model.PresetStop{Word: model.Refused, Why: Reason(err), Next: lockedHint(err, l), Advice: true, Cause: err}
	}
	return got, err
}

// presetLine is the line a refusal of preset in a project says to type after.
const presetLine = "gragas preset"

// presetApplyLine is the line that writes a project's placed files.
const presetApplyLine = presetLine + " --apply"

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
