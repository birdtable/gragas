package tool

// A round whose run steps go side by side (port.StepRunner's Ready). All that
// can refuse a step is done for every step, in the plan's order, before any
// program is started: judged, then journalled, then placed. A held run is
// refused after a run that may have left a process running (noneLeft), and in
// a round side by side which step that hits would hang on timing, so the
// whole round fails.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// readied is a round Ready made: each step's launch, and what to end.
type readied struct {
	// in is the PATH the round's steps were judged with, one for all of them.
	in       within
	b        *bound
	root     *os.Root
	launches []launch
	ends     []func()
}

// apartHere is whether steps may go side by side on this machine: all are
// runs, at one level after the floor, of grants with no cache_vars, and the
// Tool has no Home all runs share. A cache or a shared Home is a path from one
// run into another, and an isolated run beside a held one could swap a folder
// the held one is granted after its last look. A step whose level this machine
// lacks is the round's fault, at that step, before anything of it starts.
func (b *bound) apartHere(steps []plugin.Step) (bool, int, error) {
	if b.t.cfg.Home != "" || len(steps) < 2 {
		return false, 0, nil
	}
	var one plugin.Level
	var missing error
	at := 0
	for i, s := range steps {
		if s.Run == nil {
			return false, 0, nil
		}
		g, err := grantOf(b.scope.Manifest, s.Run.Program)
		if err != nil {
			return false, i, err
		}
		if len(g.cache) != 0 {
			return false, 0, nil
		}
		level, err := b.level(s.Run.Level)
		switch {
		case err != nil && missing == nil:
			missing, at = err, i
		case err != nil:
		case one != "" && level != one:
			return false, 0, nil
		default:
			one = level
		}
	}
	return missing == nil, at, missing
}

// Ready is port.StepRunner's Ready.
func (b *bound) Ready(ctx context.Context, round int, steps []plugin.Step) (port.Readied, int, error) {
	if ok, at, err := b.apartHere(steps); !ok || err != nil {
		return nil, at, err
	}
	all := make([]judgedStep, len(steps))
	for i, s := range steps {
		if err := ctx.Err(); err != nil {
			return nil, i, err
		}
		j, err := b.judge(ctx, round, i, *s.Run)
		if err != nil {
			return nil, i, err
		}
		all[i] = j
	}
	for i, j := range all {
		if err := b.journal(ctx, round, i, j); err != nil {
			return nil, i, err
		}
	}
	root, _, err := boundFolder(b.scope.Scratch.Dir, b.folder)
	if err != nil {
		return nil, 0, err
	}
	r := &readied{b: b, root: root}
	fail := func(step int, err error) (port.Readied, int, error) {
		return nil, step, errors.Join(err, r.close())
	}
	for i, j := range all {
		if err := placeAll(root, j.places); err != nil {
			return fail(i, err)
		}
	}
	for i, j := range all {
		l, end, err := b.launchOf(j)
		r.ends = append(r.ends, end)
		if err != nil {
			return fail(i, err)
		}
		r.launches = append(r.launches, l)
		r.in = j.path
	}
	return r, 0, nil
}

// Start starts the program of step i and answers its result. Steps of one
// round may be started at once. A side by side step collects no file.
func (r *readied) Start(ctx context.Context, i int) (plugin.Result, error) {
	r.b.starting(r.in)
	out, err := r.b.t.start(ctx, r.launches[i])
	return stepResult(r.root, nil, out, err)
}

// End ends the round once every Start has returned; errs is each step's error.
// It answers the step and the error the round ends in: the first of the
// plan's order. A held round after a run that may have left a process running
// fails whatever its steps answered, and the refusal of a sibling's start is
// stated only where no step has an error of its own. Where every start was
// refused, no run of this round left it, and the round ends at its first step,
// as it would in order.
func (r *readied) End(errs []error) (int, error) {
	step, err := firstError(errs)
	if len(r.launches) > 0 && r.launches[0].hold != nil {
		if left := r.b.t.noneLeft(r.launches[0]); left != nil {
			own := slices.Clone(errs)
			for i, e := range own {
				if errors.Is(e, errAfterLeft) {
					own[i] = nil
				}
			}
			none := !slices.ContainsFunc(errs, func(e error) bool { return !errors.Is(e, errAfterLeft) })
			if !none {
				step, err = firstError(own)
			}
			if !none && err == nil {
				step, err = len(errs)-1, left
			}
		}
	}
	if cerr := r.close(); cerr != nil {
		err = errors.Join(err, cerr)
	}
	return step, err
}

func (r *readied) close() error {
	for _, end := range r.ends {
		end()
	}
	if err := r.root.Close(); err != nil {
		return fmt.Errorf("close the step's folder: %w", err)
	}
	return nil
}

// firstError is the first of errs that is one, and its index.
func firstError(errs []error) (int, error) {
	for i, err := range errs {
		if err != nil {
			return i, err
		}
	}
	return 0, nil
}
