package rule

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// promoteCmd is gragas rule promote.
func promoteCmd(s kit.Session) *cobra.Command {
	var decision string
	c := &cobra.Command{
		Use:   "promote <id>",
		Short: "Move a rule one step up: proposed, trial, active",
		Long: `Move a rule one step up its life, on a decision that
decisions.jsonl holds. A must or a should goes from proposed to
trial, and from trial to active once a release tag holds it on
trial. It is refused when more tags than the rulebook's
trial_releases hold it on trial and the trial is not shown to be
younger than 30 days. A may goes straight to active. A rule that
cites no source, or with no example pair where it needs one, is
refused, naming what is missing.

  gragas rule promote <rule-id> --decision <slug>
  gragas rule promote <rule-id> --decision <slug> --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(s.RulePromote(cmd.Context(), cmd, model.PromoteStoredRule{ID: model.RuleID(args[0]), Decision: decision}))
	}
	c.Flags().StringVar(&decision, "decision", "", "The decision it stands on, by its slug")
	c.Flags().Bool("apply", false, "Write the files")
	return c
}

// demoteCmd is gragas rule demote.
func demoteCmd(s kit.Session) *cobra.Command {
	return reasonedCmd(s, &cobra.Command{
		Use:   "demote <id>",
		Short: "Take an active or trial rule back to proposed",
		Long: `Take an active or trial rule back to proposed, its id kept, for
a reason given on one line. The history keeps the reason in the
command it records. A proposed or a retired rule is refused.

  gragas rule demote <rule-id> --reason "no source holds"
  gragas rule demote <rule-id> --reason "no source holds" --apply`,
	}, func(cmd *cobra.Command, id model.RuleID, reason string) int {
		return s.RuleDemote(cmd.Context(), cmd, model.DemoteStoredRule{ID: id, Reason: reason})
	})
}

// reasonedCmd completes c as a change of one rule that is given its reason:
// the rule's id, --reason and --apply.
func reasonedCmd(s kit.Session, c *cobra.Command, run func(*cobra.Command, model.RuleID, string) int) *cobra.Command {
	var reason string
	c.Args = cobra.ExactArgs(1)
	c.Annotations = map[string]string{"writes": "with --apply"}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(run(cmd, model.RuleID(args[0]), reason))
	}
	c.Flags().StringVar(&reason, "reason", "", "Why it is done, on one line, as the record keeps it")
	c.Flags().Bool("apply", false, "Write the files")
	return c
}
