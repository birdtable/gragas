package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// together is a config read's runner that can run a round side by side: its
// runs go as steps readies them, at most mostAtOnce at once (sideBySide), and
// every other step goes through Runner. Run steps need nothing of what Runner
// adds to steps, which is for reads alone.
type together struct {
	plugins.Runner
	steps port.StepRunner
}

// Together is the round's runs side by side. All are waited for, and the error
// is the first of the plan's order; the caller's end stops them all.
func (t together) Together(ctx context.Context, round int, steps []plugin.Step) (out []plugin.Result, at int, ran bool, err error) {
	ready, at, err := t.steps.Ready(ctx, round, steps)
	if err != nil {
		return nil, at, false, err
	}
	if ready == nil {
		return nil, 0, false, nil
	}
	got, errs := make([]plugin.Result, len(steps)), make([]error, len(steps))
	// a job's panic goes on through sideBySide, and the round is ended all the same
	defer func() {
		if i, failed := ready.End(errs); failed != nil {
			out, at, ran, err = nil, i, false, failed
		}
	}()
	sideBySide(len(steps), func(i int) { got[i], errs[i] = ready.Start(ctx, i) })
	return got, 0, true, nil
}
