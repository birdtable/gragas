// Package fix is the fix command: a menu of corrections over the findings of a
// rulebook, each one an existing command's plan, folded into one plan with one
// history entry for each. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package fix

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 110

// Row is the one declaration of fix (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "fix", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Offer a fix for each finding and apply the ones you pick",
		Examples: [2]kit.Example{
			{Line: "gragas fix", Does: "show the menu over the findings"},
			{Line: "gragas fix --pick <rule>:confirm --apply", Does: "carry out the fixes picked"},
		},
		Writes:   []string{"the files the findings name"},
		Exits:    []model.Word{model.Done, model.Declined},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var picks []string
	c := &cobra.Command{
		Use:   "fix",
		Short: Row().Summary,
		Long: `Offer a correction for each finding of the rulebook and make
one plan of the ones you pick, with one history entry for
each. Each correction is the plan of a command the book has:

  renumber  the later of two rules that took one id    rule renumber
  cite      a rule that cites no source                rule edit --cite
  confirm   an active rule past its review-by          rule confirm
  owner     a rule with no owner                       rule edit --rule-owner

A finding with no correction is listed as "no fix offered",
with the command that mends it by hand. At a terminal, pick
from the menu; each question names the flag that answers it.
In a script, name each pick as <rule>:<correction>, with
=<value> for cite and owner. A renumber stands on a decision.
Off a terminal, a run with no pick prints this help.

  gragas fix
  gragas fix --pick go.errors.3:cite=rfc-9110 --pick go.errors.4:confirm
  gragas fix --pick go.errors.1:renumber --decision <slug> --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		return s.Exit(s.Fix(cmd.Context(), cmd, picks))
	}
	f := c.Flags()
	f.StringArrayVar(&picks, "pick", nil, "A correction, as <rule>:<correction>[=<value>] (repeat)")
	f.String("decision", "", "The slug of a decision the book holds")
	f.String("decision-slug", "", "The slug of the new decision")
	f.String("decision-title", "", "The title of the decision")
	f.String("decision-text", "", "What was decided and why")
	f.Bool("apply", false, "Write the files")
	return c
}
