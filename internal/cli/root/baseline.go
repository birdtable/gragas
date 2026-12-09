package root

import (
	"context"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Baseline plans the baseline req asks for in the project around the working
// folder through the one form every plan ends in, the release read from the
// releases cache as the lock names it. The words live in
// internal/cli/cmd/baseline.
func (k kitSession) Baseline(ctx context.Context, cmd kit.Cmd, req model.CountBaseline) int {
	return k.ledgerChange(ctx, cmd, "baseline", req.ID, func(ctx context.Context, w port.Ports, ask model.ChangeAsk, start string, pask coreapi.ProjectAsk) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.Baseline(ctx, w, ask, coreapi.BaselineAsk{Start: start, PinFile: pinPath, Project: pask, Count: req})
	})
}
