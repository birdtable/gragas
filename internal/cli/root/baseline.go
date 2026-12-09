package root

import (
	"context"

	"github.com/spf13/cobra"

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
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the baseline command was run with %T, not a cobra command", cmd)
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error()})
	}
	pask := k.projectAsk(string(here))
	s.applied = applyGiven(c)
	return s.ruleChange(ctx, c, []string{req.ID}, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "baseline")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.Baseline(ctx, w, ask, coreapi.BaselineAsk{Start: string(here), PinFile: pinPath, Project: pask, Count: req})
	})
}
