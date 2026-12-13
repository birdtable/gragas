package rule

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// editCmd is gragas rule edit.
func editCmd(s kit.Session) *cobra.Command {
	var statement, strength string
	c := &cobra.Command{
		Use:   "edit <id>",
		Short: "Change a rule's statement or strength",
		Long: `Change the words of a rule or how firmly it binds. Its line in
rules.jsonl is rewritten where it is and every other line stays as it
is; one entry of history.jsonl records the change. The status has
commands of its own.

  gragas rule edit go.errors.1 --strength should
  gragas rule edit go.errors.1 --statement "Wrap every error." --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req := model.EditStoredRule{ID: model.RuleID(args[0])}
		if cmd.Flags().Changed("statement") {
			req.Statement = &statement
		}
		if cmd.Flags().Changed("strength") {
			v := model.Strength(strength)
			req.Strength = &v
		}
		return s.Exit(s.RuleEdit(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&statement, "statement", "", "The rule in one sentence")
	f.StringVar(&strength, "strength", "", "How firmly it binds: must, should or may")
	f.Bool("apply", false, "Write the files")
	return c
}
