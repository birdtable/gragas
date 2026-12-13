package rule

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// retireCmd is gragas rule retire.
func retireCmd(s kit.Session) *cobra.Command {
	var by string
	c := &cobra.Command{
		Use:   "retire <id>",
		Short: "Retire a rule and keep its id",
		Long: `Retire a rule: its status becomes retired, its line and its id
stay, and one entry of history.jsonl records the step from the status
it had. --replaced-by names the rule that takes its place.

  gragas rule retire go.errors.1
  gragas rule retire go.errors.1 --replaced-by go.errors.2 --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(s.RuleRetire(cmd.Context(), cmd, model.RetireStoredRule{ID: model.RuleID(args[0]), ReplacedBy: model.RuleID(by)}))
	}
	f := c.Flags()
	f.StringVar(&by, "replaced-by", "", "The rule that takes its place")
	f.Bool("apply", false, "Write the files")
	return c
}
