package root

import (
	"context"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// Raise plans taking what waits of rule in the project around the working
// folder through the one form every plan ends in. The words live in
// internal/cli/cmd/raise.
func (k kitSession) Raise(ctx context.Context, cmd kit.Cmd, rule string) int {
	return ledgerChange(ctx, k, cmd, rule, rule, coreapi.Raise)
}
