// Package waive is the waive command: it adds one waiver of a rule for a path
// to the project's waivers file, with the reason, its kind, who answers for it
// and the day it expires, checked against the release the project's lock
// names. It lives in a package of its own below internal/cli/cmd; the root
// joins it from the generated join_gen.go.
package waive

import (
	"strings"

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
		Writes:   []string{".gragas/waivers.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	kinds := make([]string, 0, len(model.WaiverKinds()))
	for _, k := range model.WaiverKinds() {
		kinds = append(kinds, string(k))
	}
	c := &cobra.Command{
		Use:   "waive <rule>",
		Short: "Waive a rule for a path, with a reason and an end date",
		Long: `Add one waiver to the project's waivers file, .gragas/waivers.jsonl:
the rule, by its id or an alias in the release the lock names, the
path it covers, why, its kind, who answers for it and the day it
expires. The waiver gets the id w-<n>, one more than the highest in
the file, so an id is never given twice.

A waiver is recorded for any rule, a must rule too: it is the
team's record of the exception. gragas never writes the tool's own
suppression: the plan prints it, for each tool entry the rule binds,
as the tool's plugin words it and citing the waiver's id, for you to
write. A tool whose plugin gives no comment is a line that says to
write it by hand. An active waiver of
the same rule and path ends done, with nothing to do. An expiry
before today is refused, and so is a waivers file not in gragas's
own form, since a waive writes the file whole.

  gragas waive <id> --path internal/legacy --reason "old code, rewritten in Q1" \
    --waiver-kind planned-fix --waiver-owner platform --expiry 2027-03-31
  gragas waive <id> --path internal/legacy --reason "old code, rewritten in Q1" \
    --waiver-kind planned-fix --waiver-owner platform --expiry 2027-03-31 --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	var req model.WaiveRule
	var kind string
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req.Rule, req.Kind = args[0], model.WaiverKind(kind)
		return s.Exit(s.Waive(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&req.Path, "path", "", "The file, folder or pattern the waiver covers, relative to the project's root")
	f.StringVar(&req.Reason, "reason", "", "Why it is done, on one line, as the record keeps it")
	f.StringVar(&kind, "waiver-kind", "", "Why the waiver stands: "+strings.Join(kinds, ", "))
	f.StringVar(&req.Owner, "waiver-owner", "", "The person or team who answers for the waiver")
	f.StringVar(&req.Expiry, "expiry", "", "The day the waiver expires, YYYY-MM-DD, today or later")
	f.StringVar(&req.Ticket, "ticket", "", "A tracker reference, if there is one")
	f.Bool("apply", false, "Write the files")
	return c
}
