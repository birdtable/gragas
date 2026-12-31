// Package raise is the raise command: it takes into force the value of one
// rule that waits after an upgrade, stricter or looser, and builds the
// project's files again with it. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package raise

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 443

// Row is the one declaration of raise (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "raise", Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Take the value of a rule that waits into force",
		Examples: [2]kit.Example{
			{Line: "gragas raise <rule>", Does: "show the plan"},
			{Line: "gragas raise <rule> --apply", Does: "take the value that waits"},
		},
		Writes:   []string{".gragas/lock.json", ".gragas/presets", ".gragas/history.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "raise <rule>",
		Short: "Take the value of a rule that waits into force",
		Long: `Take into force what waits of one rule, named by its id or an alias.

An upgrade turns no build red and loosens none: a new rule waits at
report, and a rule that got stricter or looser keeps the value it
had. The lock keeps both values. raise takes the one that waits,
stricter or looser, takes the rule out of what waits, and writes the
files placed for the project's tools again.

  gragas raise std.errors.4
  gragas raise std.errors.4 --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
		RunE: func(cmd *cobra.Command, args []string) error {
			return s.Exit(s.Raise(cmd.Context(), cmd, args[0]))
		},
	}
	c.Flags().Bool("apply", false, "Write the files")
	return c
}
