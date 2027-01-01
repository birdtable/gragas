package rule

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// editCmd is gragas rule edit.
func editCmd(s kit.Session) *cobra.Command {
	var statement, strength, owner, reviewBy, zeroBy string
	var sources []string
	c := &cobra.Command{
		Use:   "edit <id>",
		Short: "Change a rule's statement, strength, owner or dates",
		Long: `Change the words of a rule, how firmly it binds, who answers for it,
or the day it is to be reviewed by or held by. Its line is
rewritten where it is, the owner among its tags, and every other line
stays as it is; one entry of history.jsonl records
the change. An empty --rule-owner, --review-by or --zero-by takes it away.
The owner is a tag owner.<name> that tags.jsonl already holds. The
status has commands of its own.
--source cites one more source, and may be given more than once; it takes
none away. A source the rule cites already stays as it is, one cited for
the check too.

  gragas rule edit <rule-id> --strength should
  gragas rule edit <rule-id> --statement "Wrap every error." --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req := model.EditStoredRule{ID: model.RuleID(args[0]), Sources: sources}
		if cmd.Flags().Changed("statement") {
			req.Statement = &statement
		}
		if cmd.Flags().Changed("strength") {
			v := model.Strength(strength)
			req.Strength = &v
		}
		for flag, to := range map[string]struct {
			value string
			field **string
		}{"rule-owner": {owner, &req.Owner}, "review-by": {reviewBy, &req.ReviewBy}, "zero-by": {zeroBy, &req.ZeroBy}} {
			if cmd.Flags().Changed(flag) {
				*to.field = &to.value
			}
		}
		return s.Exit(s.RuleEdit(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&statement, "statement", "", "The rule in one sentence")
	f.StringVar(&strength, "strength", "", "How firmly it binds: must, should or may")
	f.StringVar(&owner, "rule-owner", "", "Who answers for it: the name in an owner tag")
	f.StringVar(&reviewBy, "review-by", "", "The day it is to be reviewed by, YYYY-MM-DD")
	f.StringVar(&zeroBy, "zero-by", "", "When it is to be zero: a day, YYYY-MM-DD; baseline also takes a stage")
	f.StringArrayVar(&sources, "source", nil, "A source it rests on, by its slug")
	f.Bool("apply", false, "Write the files")
	return c
}
