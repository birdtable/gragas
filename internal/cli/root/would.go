package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// WouldChange is the plan command: the change upgrade or preset would plan,
// shown with the rules it moves, and never applied.
func (k kitSession) WouldChange(ctx context.Context, cmd kit.Cmd) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the plan command was run with %T, not a cobra command", cmd)
	}
	to, err := c.Flags().GetString("to")
	if err != nil {
		return s.die("the plan command has no --to: %v", err)
	}
	if c.Flags().Changed("to") && to == "" {
		return s.end(ending{word: model.Usage, what: "--to is empty: it names the release to plan the move to", next: helpLine(c)})
	}
	rulebook, err := c.Flags().GetString("rulebook")
	if err != nil {
		return s.die("the plan command has no --rulebook: %v", err)
	}
	if c.Flags().Changed("rulebook") && rulebook == "" {
		return s.end(ending{word: model.Usage, what: "--rulebook is empty: it names the rulebook of the pin that moves", next: helpLine(c)})
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	book, err := k.HoldsRulebook(ctx)
	if err != nil {
		return s.uncheckedFolder(err)
	}
	base, at, typed, code, ok := s.subject(ctx, c, c.Flags().Args(), here)
	if !ok {
		return code
	}
	if base {
		if code, ok := s.baseTakes(c); !ok {
			return code
		}
		move := k.baseMove(coreapi.BaseUpgradeAsk{Root: at, Version: to, Look: true, Typed: typed}, "plan")
		return s.changeRun(ctx, c, c.Flags().Args(), func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
			return move(ctx, w, ask)
		}, planRun{look: true})
	}
	pask := k.projectAsk(string(here))
	pask.Releases = s.releases(true, "")
	if !book {
		if err := s.askCompiler(); err != nil {
			return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
		}
	}
	return s.changeRun(ctx, c, c.Flags().Args(), func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "plan")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.ProjectPlan(ctx, w, ask, coreapi.UpgradeAsk{Start: string(here), PinFile: pinPath, InRulebook: book, Rulebook: rulebook, Version: to, Build: s.build.Version, Project: pask, Line: s.line})
	}, planRun{look: true, upgrade: typed})
}
