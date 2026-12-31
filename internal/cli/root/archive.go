package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Archive archives the rulebook in the working folder in favour of the one req
// names, through the one form every plan ends in, asking for this rulebook by
// name besides the yes: a declined run ends on the line that gives both,
// --apply and --confirm. A rulebook whose name cannot be read has no plan
// either, and the plan says why. The words live in internal/cli/cmd/archive.
func (k kitSession) Archive(ctx context.Context, cmd kit.Cmd, req model.ArchiveRulebook, confirmed string) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the archive command was run with %T, not a cobra command", cmd)
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	s.applied = applyGiven(c)
	pr := planRun{ask: s.canAsk(), name: coreapi.RulebookName(ctx, s.p.World, root), what: "rulebook", confirmed: confirmed}
	args := []string{req.Successor}
	return s.changeRun(ctx, c, args, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "archive")
		if err != nil {
			return nil, nil, err
		}
		// A run that needs the successor fetched ends on the line that fetches it and
		// asks again: the name is typed once the plan has been read, never before.
		_, again, err := s.planLinesAt(ruleArgv(c, args))
		if err != nil {
			return nil, nil, err
		}
		return coreapi.Archive(ctx, w, s.releases(s.applied, again), ask, req)
	}, pr)
}
