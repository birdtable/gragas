package root

import (
	"context"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// reasonUsage is --reason's one meaning in every command (cli.commands.11):
// why the change is made, on one line, as its history line keeps it.
const reasonUsage = "Why it is done, on one line, as the history line keeps it"

// ruleDemote is `gragas rule demote`: an active or trial rule back to
// proposed, on a reason the history line keeps in the command it records.
func (s *session) ruleDemote(ctx context.Context) *cobra.Command {
	var reason string
	c := &cobra.Command{
		Use:   "demote <id>",
		Short: "Take an active or trial rule back to proposed",
		Long: `Take an active or trial rule back to proposed, its id kept,
for a reason given on one line. The history line keeps the
reason, and explain prints it while the rule stays proposed.
Once proposed, the rule may lose its last source with rule
edit --uncite. A proposed rule is left as it is; a retired one
is refused, since restore brings it back.

  gragas rule demote <id> --reason "a public source is wanted"
  gragas rule demote <id> --reason "a public source is wanted" --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{writes: "with --apply"},
	}
	c.RunE = func(_ *cobra.Command, args []string) error {
		if code, ok := s.asked(ctx, c, []prompted{{flag: "--reason", ask: "Why does it go back to proposed, on one line?", to: &reason}}); !ok {
			return exitErr(code)
		}
		req := model.DemoteRule{ID: args[0], Reason: reason}
		return exitErr(s.ruleChange(ctx, c, args, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.RuleDemote(ctx, w, ask, req)
		}))
	}
	c.Flags().StringVar(&reason, "reason", "", reasonUsage)
	c.Flags().BoolVar(&s.applied, "apply", false, "Write the files")
	return c
}
