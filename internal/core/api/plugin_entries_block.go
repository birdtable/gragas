package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// noting is a read's runner that says in seen what it did of the read's runs.
type noting struct {
	together
	seen *runsSeen
}

// runsSeen is whether a runner ran a program, and whether its failure says what
// to do already: it refused the program or was not ready for it, or it named
// the block itself.
type runsSeen struct{ ran, answered bool }

func (s *runsSeen) note(err error, steps ...plugin.Step) {
	s.ran = s.ran || slices.ContainsFunc(steps, func(p plugin.Step) bool { return p.Run != nil })
	s.answered = s.answered || errors.Is(err, port.ErrRefused) || errors.Is(err, port.ErrStepNotReady) ||
		errors.Is(err, port.ErrMayBeTheBlock)
}

func (n noting) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	res, err := n.together.Run(ctx, round, step, s)
	n.seen.note(err, s)
	if err != nil {
		return res, fmt.Errorf("%w", err)
	}
	return res, nil
}

// Together is together's, its steps noted where it ran them.
func (n noting) Together(ctx context.Context, round int, steps []plugin.Step) ([]plugin.Result, int, bool, error) {
	got, at, ok, err := n.together.Together(ctx, round, steps)
	if ok || err != nil {
		n.seen.note(err, steps...)
	}
	return got, at, ok, err
}

// blockMayBe is err of a read, and where the settings hold every program and
// the read ran one, with the block named as what may be why, unless the
// runner's own failure says what to do or the read was cancelled.
func (r pluginRead) blockMayBe(ctx context.Context, err error, seen runsSeen) error {
	if !seen.ran || seen.answered || ctx.Err() != nil || r.sandbox.Floor() != model.Sandboxed {
		return err
	}
	return fmt.Errorf("%w; %s", err, model.MayBeTheBlock)
}
