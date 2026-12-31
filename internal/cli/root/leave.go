package root

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Leave plans the taking out of what gragas wrote in the project whose folder
// is the working one, through the one form every plan ends in; with keep the
// linters' placed files stay. The release is read from the cache alone, so a
// run fetches nothing. The words live in internal/cli/cmd/leave.
func (k kitSession) Leave(ctx context.Context, cmd kit.Cmd, keep bool) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("leave was run with %T, not a cobra command", cmd)
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	at := coreapi.LedgerAsk{Start: string(here), PinFile: pinPath, Project: k.projectAsk(string(here))}
	s.applied = applyGiven(c)
	return s.ruleChange(ctx, c, nil, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, c.Name())
		if err != nil {
			return nil, nil, err
		}
		ch, err := coreapi.Leave(w, ask, at, keep)
		if err != nil {
			return nil, nil, fmt.Errorf("know which names the plan may not say: %w", err)
		}
		return ch, nil, nil
	})
}
