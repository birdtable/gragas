package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReleaseReview plans the line that records a review of a checker's built
// files, and writes it with --apply. The line's who is the reviewer typed. The
// name git is set to here is shown beside it on the screen and kept nowhere, and
// a repository where git has none goes on without.
func (k kitSession) ReleaseReview(ctx context.Context, cmd kit.Cmd, checker, reviewer string, req model.ReleaseRequest) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the release command was run with %T, not a cobra command", cmd)
	}
	req = slashedFolders(req)
	for _, dir := range []string{req.Checkers, req.GoAnalyzers} {
		if dir == "" {
			continue
		}
		if code, ok := s.noFolderUnkept(c, dir); !ok {
			return code
		}
	}
	return s.ruleStore(ctx, c, true, func(w port.Ports, ask model.ChangeAsk, gitName string) (*model.RuleStorePlan, error) {
		return coreapi.PlanCheckerReview(ctx, w, ask, gitName, recordLine,
			coreapi.ReviewAsk{Checker: checker, Reviewer: reviewer, CheckersDir: req.Checkers, GoAnalyzers: req.GoAnalyzers})
	})
}
