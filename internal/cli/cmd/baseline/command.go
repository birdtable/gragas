// Package baseline is the baseline command: it records one baseline, a
// rule's counted debt for one tool, in the project's baselines file, or
// lowers the count of one recorded, checked against the release the
// project's lock names. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package baseline

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 430

// Row is the one declaration of baseline (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "baseline", Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Record today's findings so only new ones fail",
		Examples: [2]kit.Example{
			{Line: "gragas baseline <id> --count <n>", Does: "show the plan"},
			{Line: "gragas baseline <id> --count <n> --apply", Does: "lower the count"},
		},
		Writes:   []string{".gragas/baselines.json"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "baseline <id>",
		Short: "Record today's findings so only new ones fail",
		Long: `Record one baseline in the project's baselines file,
.gragas/baselines.json, or change the one of that id: a rule's
findings of one tool, counted, with who answers for them and the
day the count must reach zero. The count is yours: gragas runs no
tool to count it.

A new baseline gives its rule, by its id or an alias in the release
the lock names, the tool, a count above zero, the owner, the zero-by
and the ticket the debt is followed on. A recorded one takes a lower
count, a new owner or ticket, or an earlier zero-by. A count may only shrink: a larger one is refused,
naming the growth. A count of 0 closes the baseline, and the record
stays. A request that changes nothing ends done, with nothing to do.
A baselines file not in gragas's own form is refused, since a
baseline writes the file whole.

  gragas baseline go-errors-legacy --rule <id> --tool linter \
    --count 42 --baseline-owner platform --zero-by 2027-06-30 \
    --ticket acme/api#12
  gragas baseline go-errors-legacy --count 30 --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	var req model.CountBaseline
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req.ID, req.Counted = args[0], cmd.Flags().Changed("count")
		return s.Exit(s.Baseline(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&req.Rule, "rule", "", "The rule whose debt is counted, by its id or alias; a new baseline gives it")
	f.StringVar(&req.Tool, "tool", "", "The tool's slug, as gragas tools shows")
	f.IntVar(&req.Count, "count", 0, "The count of the rule's findings now; no more than the recorded one")
	f.StringVar(&req.Owner, "baseline-owner", "", "The person or team who answers for the debt")
	f.StringVar(&req.ZeroBy, "zero-by", "", "The zero-by date, YYYY-MM-DD")
	f.StringVar(&req.Ticket, "ticket", "", "The issue the debt is followed on, owner/repo#N; a new baseline gives it")
	f.Bool("apply", false, "Write the files")
	return c
}
