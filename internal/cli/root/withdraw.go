package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Withdraw plans the withdrawal of req.Release through the one form every
// plan ends in, asking for the release besides the yes: a declined run ends on
// the line that gives both, --apply and --confirm. The words live in
// internal/cli/cmd/withdraw.
func (k kitSession) Withdraw(ctx context.Context, cmd kit.Cmd, req model.WithdrawRelease, confirmed string) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the withdraw command was run with %T, not a cobra command", cmd)
	}
	s.applied = applyGiven(c)
	pr := planRun{ask: s.canAsk(), name: req.Release, what: "release", confirmed: confirmed}
	return s.changeRun(ctx, c, []string{req.Release}, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.Withdraw(ctx, w, ask, req)
	}, pr)
}
