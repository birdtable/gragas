package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Upgrade shows the plan of moving the project around the working folder
// from the release its lock holds to the one its pin names, both read from
// the releases cache. This build shows the plan and applies nothing, so the
// form asks nothing (run.Plan's Shown), and the declined run names gragas
// status, since there is no --apply to type. The words live in
// internal/cli/cmd/upgrade.
func (k kitSession) Upgrade(ctx context.Context, cmd kit.Cmd) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the upgrade command was run with %T, not a cobra command", cmd)
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	pask := k.projectAsk(string(here))
	return s.changeRun(ctx, c, nil, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "upgrade")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.Upgrade(ctx, w, ask, coreapi.UpgradeAsk{Start: string(here), PinFile: pinPath, Project: pask})
	}, planRun{shown: true, next: "gragas status"})
}
