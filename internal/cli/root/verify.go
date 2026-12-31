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
