package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// start runs the command on one side in a sandboxed folder of its own. Every
// way it does not end by itself is a *claimNotRun, but the caller's cancel.
func (c *claimCommand) start(ctx context.Context, p port.Ports, l project.Loaded, s claimPlaced) (_ model.Output, err error) {
	failed := func(err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if errors.Is(err, port.ErrUnavailable) {
			return &claimNotRun{sandbox: true, why: "sandbox missing, and a claim's command runs in none but it " +
				"(`sandbox = \"netblock\"` in the settings turns it on, where the system has a block): " + err.Error()}
		}
		return notRun(err.Error())
	}
	sc, err := p.Sandbox.Prepare(ctx, model.Prepare{Level: model.Sandboxed, Fixtures: slices.Concat(c.files, s.example), Claim: true})
	if err != nil {
		return model.Output{}, failed(err)
	}
	defer func() {
		if rerr := p.Sandbox.Release(sc); rerr != nil && err == nil {
			err = fmt.Errorf("the scratch folder of a claim's command could not be removed: %w", rerr)
		}
	}()
	args := make([]string, 0, len(c.claim.Line.Try)-1)
	for _, a := range c.claim.Line.Try[1:] {
		args = append(args, strings.ReplaceAll(a, "{file}", s.file))
	}
	out, err := p.Steps.TryCommand(ctx, model.TryCommand{Root: l.Root, Name: c.claim.Line.Try[0], Program: c.program, Args: args, Scratch: sc})
	switch {
	case err != nil:
		return model.Output{}, failed(err)
	case out.Code < 0:
		return model.Output{}, notRun("a signal ended the command")
	case out.Cut:
		return model.Output{}, notRun("the command printed more than is read")
	}
	return out, nil
}
