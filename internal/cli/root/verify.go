package root

import (
	"context"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// VerifyProject is verify for the project around the working folder
// (coreapi.VerifyProject), with this build as the engine.
func (k kitSession) VerifyProject(ctx context.Context) (model.Verify, error) {
	return inProjectOf(ctx, k, "verify", func(ctx context.Context, p port.Ports, here string) (model.Verify, error) {
		ask := k.projectAsk(here)
		ask.Engine = k.s.build.Version
		return coreapi.VerifyProject(ctx, p, here, pinPath, ask)
	})
}

// ShowClaimCommands is verify approve's list for the project around the working
// folder (coreapi.ShowClaimCommands).
func (k kitSession) ShowClaimCommands(ctx context.Context) ([]model.ClaimCommand, error) {
	return inProjectOf(ctx, k, "verify", func(ctx context.Context, p port.Ports, here string) ([]model.ClaimCommand, error) {
		return coreapi.ShowClaimCommands(ctx, p, here, pinPath, k.projectAsk(here))
	})
}

// ApproveClaimCommand records the yes to the command of digest
// (coreapi.ApproveClaimCommand).
func (k kitSession) ApproveClaimCommand(ctx context.Context, digest model.Digest) (model.ClaimCommand, error) {
	return inProjectOf(ctx, k, "verify", func(ctx context.Context, p port.Ports, here string) (model.ClaimCommand, error) {
		return coreapi.ApproveClaimCommand(ctx, p, here, pinPath, k.projectAsk(here), digest)
	})
}
