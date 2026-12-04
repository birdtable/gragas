// Package withdraw is the withdraw command: it adds one release of this
// rulebook to its withdrawn list, withdrawn.yaml at the root, with the reason,
// so every project that pins the release is told at its next fetch. Nothing
// takes a withdrawal back (A9), so besides --apply it asks for the release by
// name. It lives in a package of its own below internal/cli/cmd; the root
// joins it from the generated join_gen.go.
package withdraw

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 310

// Row is the one declaration of withdraw (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "withdraw", Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Withdraw a release that should not be used",
		Examples: [2]kit.Example{
			{Line: "gragas withdraw <v> --reason <why>", Does: "show the plan"},
			{Line: "gragas withdraw <v> --apply --confirm <v>", Does: "withdraw it, for good"},
		},
		Writes:   []string{"the withdrawn list", "history.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "withdraw <release>",
		Short: "Withdraw a release, with the reason, for good",
		Long: `Add one release of this rulebook to its withdrawn list,
withdrawn.yaml at the root of the rulebook, with the reason and
today's date, and one history entry. A project that pins the
release is told at its next fetch. The release is one this
rulebook tagged v<release>; any other is refused.

A withdrawal is never taken back, so it is written only with
--apply and --confirm naming the release, or at a terminal, with
a yes and the release typed. A release already withdrawn ends
done, with nothing to do.

  gragas withdraw 1.1.0 --reason "rule 12 blocks every merge"
  gragas withdraw 1.1.0 --reason "rule 12 blocks every merge" --apply --confirm 1.1.0`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply and --confirm"},
	}
	var reason, confirm string
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(s.Withdraw(cmd.Context(), cmd, model.WithdrawRelease{Release: args[0], Reason: reason}, confirm))
	}
	c.Flags().StringVar(&reason, "reason", "", "Why it is done, on one line, as the history line keeps it")
	c.Flags().StringVar(&confirm, "confirm", "", "The release again, to write it: a withdrawal is never taken back")
	c.Flags().Bool("apply", false, "Write the files")
	return c
}
