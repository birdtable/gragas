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
// to do already or has a cause of its own: it refused the program or was not
// ready for it, it named the block itself, or it failed at a read step.
type runsSeen struct{ ran, answered bool }

func (s *runsSeen) note(err error, steps ...plugin.Step) {
	s.ran = s.ran || slices.ContainsFunc(steps, func(p plugin.Step) bool { return p.Run != nil })
	s.answered = s.answered || errors.Is(err, port.ErrRefused) || errors.Is(err, port.ErrStepNotReady) ||
		errors.Is(err, port.ErrMayBeTheBlock)
}

func (n noting) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	res, err := n.together.Run(ctx, round, step, s)
	n.seen.note(err, s)
	// a read step starts no program, so its failure is not the block's
	n.seen.answered = n.seen.answered || err != nil && s.Run == nil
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

// blockMayBe is err of a read, and where the settings hold every program
// (floor) and the read ran one, with the block named as what may be why, unless
// the runner's failure is answered, err is a refusal of gragas's own or a call
// over its limit of time, which starts no program, or the read was cancelled.
func (s runsSeen) blockMayBe(ctx context.Context, floor model.Level, err error) error {
	if !s.ran || s.answered || errors.Is(err, port.ErrRefused) || ctx.Err() != nil || floor != model.Sandboxed {
		return err
	}
	if limit, ok := errors.AsType[*plugin.LimitError](err); ok && limit.What == plugin.LimitTime {
		return err
	}
	return fmt.Errorf("%w; %w", err, port.ErrMayBeTheBlock)
}
