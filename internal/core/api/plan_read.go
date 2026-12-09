package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
)

// planRead is a change's Plan that reads the project again each time it is
// asked: read gives what the plan is made from and the inputs it depends on,
// and plan makes the delta and its sections from that alone. An error read
// returns is the plan's.
func planRead[I any](command string, read func(ctx context.Context) (I, []model.Input, error), plan func(I) (model.Delta, []model.Section)) func(context.Context) (model.Plan, error) {
	return func(ctx context.Context) (model.Plan, error) {
		in, inputs, err := read(ctx)
		if err != nil {
			return model.Plan{}, err
		}
		delta, sections := plan(in)
		return model.Plan{Command: command, Delta: delta, Sections: sections, Inputs: inputs}, nil
	}
}
