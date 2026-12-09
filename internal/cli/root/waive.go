package root

import (
	"context"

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
	return k.ledgerChange(ctx, cmd, "waive", req.Rule, func(ctx context.Context, w port.Ports, ask model.ChangeAsk, start string, pask coreapi.ProjectAsk) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.Waive(ctx, w, ask, coreapi.WaiveAsk{Start: start, PinFile: pinPath, Project: pask, Rule: req})
	})
}

// ledgerChange plans the change mk makes of a ledger of the project around
// the working folder, the waivers or the baselines file, through the one
// form every plan ends in: the command named, its one word arg, and mk given
// the ports with the remote, the change asked, the working folder and the
// project ask.
func (k kitSession) ledgerChange(ctx context.Context, cmd kit.Cmd, name, arg string, mk func(context.Context, port.Ports, model.ChangeAsk, string, coreapi.ProjectAsk) (*coreapi.Change, *model.Refusal, error)) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the %s command was run with %T, not a cobra command", name, cmd)
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error()})
	}
	pask := k.projectAsk(string(here))
	s.applied = applyGiven(c)
	return s.ruleChange(ctx, c, []string{arg}, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, name)
		if err != nil {
			return nil, nil, err
		}
		return mk(ctx, w, ask, string(here), pask)
	})
}
