package root

import (
	"context"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Waive plans the waiver req asks for in the project around the working
// folder through the one form every plan ends in, the release read from the
// releases cache as the lock names it. The words live in
// internal/cli/cmd/waive.
func (k kitSession) Waive(ctx context.Context, cmd kit.Cmd, req model.WaiveRule) int {
	req.Path = filepath.ToSlash(req.Path)
	return ledgerChange(ctx, k, cmd, req.Rule, req, coreapi.Waive)
}

// ledgerChange plans req, the change plan makes of a ledger of the project
// around the working folder, the waivers or the baselines file, through the
// one form every plan ends in: the command, named by its cobra name, its one
// word arg, and plan given the ports with the remote, the change asked and
// where the ledger is (the working folder, the pin and the project ask).
func ledgerChange[R any](ctx context.Context, k kitSession, cmd kit.Cmd, arg string, req R, plan func(context.Context, port.Ports, model.ChangeAsk, coreapi.LedgerAsk, R) (*coreapi.Change, *model.Refusal, error)) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("a ledger command was run with %T, not a cobra command", cmd)
	}
	name := c.Name()
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	at := coreapi.LedgerAsk{Start: string(here), PinFile: pinPath, Project: k.projectAsk(string(here))}
	s.applied = applyGiven(c)
	return s.ruleChange(ctx, c, []string{arg}, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, name)
		if err != nil {
			return nil, nil, err
		}
		return plan(ctx, w, ask, at, req)
	})
}
