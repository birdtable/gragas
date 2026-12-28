// Package waive is the waive command: it adds one skip of a rule for a path to
// the pin, with the reason, who answers for it and the last day it stands, checked against the release the project's lock
// names. It lives in a package of its own below internal/cli/cmd; the root
// joins it from the generated join_gen.go.
package waive

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 420

// Row is the one declaration of waive (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "waive", Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Waive a rule for a path, with a reason and an end date",
		Examples: [2]kit.Example{
			{Line: "gragas waive <id> --path <p> ...", Does: "show the plan"},
			{Line: "gragas waive <id> ... --apply", Does: "record the waiver"},
		},
		Writes:   []string{".gragas/pin.json"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "waive <rule>",
		Short: "Waive a rule for a path, with a reason and an end date",
		Long: `Add one line to skip in .gragas/pin.json: the rule, by its id or an
alias in the release the lock names, the folder or file it covers,
why, who answers for it and the last day it stands. Every other byte
of the pin stays.

A skip is written for any rule, a must rule too: it is the team's
record of the exception. A path of . is the whole project, and a path
is no pattern. gragas never writes the tool's own suppression: the
plan prints it, for each tool entry the rule binds, as the tool's
plugin words it and citing the rule's id, for you to write. A tool
whose plugin gives no comment is a line that says to write it by
hand. A skip of the same rule and path ends done, with nothing to do,
and so does the project under a skip with no until. Any other path
under one is given its own line. An expiry before today is refused.

  gragas waive <id> --path internal/legacy --reason "old code, rewritten in Q1" \
    --waiver-owner platform --expiry 2027-03-31
  gragas waive <id> --path internal/legacy --reason "old code, rewritten in Q1" \
    --waiver-owner platform --expiry 2027-03-31 --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	var req model.WaiveRule
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req.Rule = args[0]
		return s.Exit(s.Waive(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&req.Path, "path", "", "The file or folder the waiver covers, relative to the project's root; . for all of it")
	f.StringVar(&req.Reason, "reason", "", "Why it is done, on one line, as the record keeps it")
	f.StringVar(&req.Owner, "waiver-owner", "", "The person or team who answers for the waiver")
	f.StringVar(&req.Expiry, "expiry", "", "The day the waiver expires, YYYY-MM-DD, today or later")
	f.Bool("apply", false, "Write the files")
	return c
}
