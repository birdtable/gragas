package root

import (
	"context"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Bind plans one more binding of a rule, and writes it with --apply.
func (k kitSession) Bind(ctx context.Context, cmd kit.Cmd, req model.BindStoredRule) int {
	s := k.s
	return s.ruleWord(ctx, cmd, func(w port.Ports, ask model.ChangeAsk, who string) (*model.RuleStorePlan, error) {
		project := k.projectAsk(string(ask.Root))
		project.Plugins.Command = "bind"
		entries := coreapi.BindEntries(w, project, ask.Root)
		return coreapi.PlanRuleBind(ctx, w, coreapi.BindAsk{ChangeAsk: ask, Who: who, Record: recordLine, Entries: entries}, req)
	})
}
