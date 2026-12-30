// Package decision is the decision command: it records a decision a rule's step
// can stand on, as a plan shown first and written only with --apply. It lives
// in a package of its own below internal/cli/cmd; the root joins it from the
// generated join_gen.go.
package decision

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 33

// Row is the one declaration of decision (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "decision", Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		Then:    []string{"new", "govern"},
		Summary: "Record a decision, with what it rejected",
		Examples: [2]kit.Example{
			{Line: "gragas decision new", Does: "record a decision"},
			{Line: "gragas decision new --slug <slug> ... --apply", Does: "write it"},
		},
		Writes:   []string{"decisions.jsonl", "history.jsonl", "rulebook.json"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "decision",
		Short: "Record a decision, with what it rejected",
		Long: `A decision says what was chosen, why, and what was not.
gragas rule promote stands on one, and so does a change of the
governance.

  gragas decision new
  gragas decision govern`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	c.AddCommand(newCmd(s), governCmd(s))
	return c
}

// newCmd is gragas decision new.
func newCmd(s kit.Session) *cobra.Command {
	var slug, title, text string
	var rejected []string
	c := &cobra.Command{
		Use:   "new",
		Short: "Record a decision",
		Long: `Record a decision, made today under the name git is set to.
The plan is one line of decisions.jsonl and one entry of history.jsonl.
--rejected names an option not taken, with why, and may be given more
than once.

  gragas decision new
  gragas decision new --slug wrap-errors --title "Wrap every error" --text "Wrapping keeps the cause." --rejected "return errors bare: the step is lost" --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		req := model.NewDecisionRecord{Slug: slug, Title: title, Text: text, Rejected: rejected}
		return s.Exit(s.DecisionNew(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&slug, "slug", "", "The name it is cited by")
	f.StringVar(&title, "title", "", "What it is called")
	f.StringVar(&text, "text", "", "What was decided, and why")
	f.StringArrayVar(&rejected, "rejected", nil, "An option not taken, with why")
	f.Bool("apply", false, "Write the files")
	return c
}

// governCmd is gragas decision govern.
func governCmd(s kit.Session) *cobra.Command {
	var decision, field, value string
	c := &cobra.Command{
		Use:   "govern",
		Short: "Change one field of the governance, on a decision",
		Long: `Change one field of the governance in rulebook.json, on a decision the
rulebook holds. The plan is that field and one entry of history.jsonl,
which the release gate takes the change by. A new trial_releases counts
from the merge after the one that brings it.

  gragas decision govern
  gragas decision govern --decision wrap-errors --setting review_days --new-value 180 --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		req := model.GovernRulebook{Decision: decision, Field: field, Value: value}
		return s.Exit(s.DecisionGovern(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&decision, "decision", "", "The decision it stands on, by its slug")
	f.StringVar(&field, "setting", "", "The field of the governance")
	f.StringVar(&value, "new-value", "", "Its new value; publishers between commas")
	f.Bool("apply", false, "Write the files")
	return c
}
