package rule

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// retireCmd is gragas rule retire.
func retireCmd(s kit.Session) *cobra.Command {
	var by, reason string
	c := &cobra.Command{
		Use:   "retire <id>",
		Short: "Retire a rule and keep its id",
		Long: `Retire a rule: its status becomes retired, its line and its id
stay, and one entry of history.jsonl records the step from the status
it had. --replaced-by names the rule that takes its place, and
--reason says why, on one line: the history keeps it in the command
it records.

  gragas rule retire <rule-id>
  gragas rule retire <rule-id> --replaced-by <other-id> --apply
  gragas rule retire <rule-id> --reason "the tool has it built in"`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		// An empty value that was typed is refused as a blank one is: read
		// as none, a script's empty variable would retire the rule unsaid.
		if reason == "" && cmd.Flags().Changed("reason") {
			reason = " "
		}
		return s.Exit(s.RuleRetire(cmd.Context(), cmd, model.RetireStoredRule{ID: model.RuleID(args[0]), ReplacedBy: model.RuleID(by), Reason: reason}))
	}
	f := c.Flags()
	f.StringVar(&by, "replaced-by", "", "The rule that takes its place")
	f.StringVar(&reason, "reason", "", "Why it is done, on one line, as the record keeps it")
	f.Bool("apply", false, "Write the files")
	return c
}
