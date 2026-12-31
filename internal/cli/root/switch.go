package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Switch moves the project around the working folder to the release of another
// rulebook that req names, through the one form every plan ends in, asking for
// the rulebook besides the yes: a declined run ends on the line that gives both,
// --apply and --confirm, and holds the hash typed. The words live in
// internal/cli/cmd/switch.
func (k kitSession) Switch(ctx context.Context, cmd kit.Cmd, req model.SwitchRulebook, confirmed string) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the switch command was run with %T, not a cobra command", cmd)
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	pask := k.projectAsk(string(here))
	pask.Releases = s.releases(true, "")
	if pask.Books, err = s.bookAnswers(c); err != nil {
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	}
	left, err := c.Flags().GetString("rulebook")
	if err != nil {
		return s.die("%v", err)
	}
	s.applied = applyGiven(c)
	if err := s.askCompiler(); err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	pr := planRun{ask: s.canAsk(), name: req.Rulebook, what: "rulebook", confirmed: confirmed, hard: "this moves the project to another rulebook"}
	return s.changeRun(ctx, c, []string{req.Rulebook, req.Version}, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "switch")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.Switch(ctx, w, ask, coreapi.SwitchAsk{Start: string(here), PinFile: pinPath, Project: pask, Left: left,
			Rulebook: req.Rulebook, Source: req.Source, Version: req.Version, ContentHash: req.ContentHash, Same: req.Same, Publishers: req.Publishers, Line: s.line})
	}, pr)
}
