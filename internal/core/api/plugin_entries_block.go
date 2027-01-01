package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// noting is a read's runner that says in failed whether a run of it exited
// non-zero.
type noting struct {
	together
	failed *bool
}

func (n noting) Run(ctx context.Context, round, step int, s plugin.Step) (plugin.Result, error) {
	res, err := n.together.Run(ctx, round, step, s)
	n.note(res)
	if err != nil {
		return res, fmt.Errorf("%w", err)
	}
	return res, nil
}

// Together is together's, each of its results noted.
func (n noting) Together(ctx context.Context, round int, steps []plugin.Step) ([]plugin.Result, int, bool, error) {
	got, at, ok, err := n.together.Together(ctx, round, steps)
	for _, res := range got {
		n.note(res)
	}
	return got, at, ok, err
}

func (n noting) note(res plugin.Result) {
	if res.Exit != nil && *res.Exit != 0 {
		*n.failed = true
	}
}

// blockMayBe is err of a read, and where the settings hold every program and a
// run of it failed, with the block named as what may be why.
func (r pluginRead) blockMayBe(err error, failed bool) error {
	if !failed || r.sandbox.Floor() != model.Sandboxed {
		return err
	}
	return fmt.Errorf("%w; %s", err, model.MayBeTheBlock)
}
