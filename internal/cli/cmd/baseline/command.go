// Package baseline is the baseline command: it records the findings a linter's
// report holds, by rule and file, so that only new ones are seen. It lives in
// a package of its own below internal/cli/cmd; the root joins it from the
// generated join_gen.go.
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
			{Line: "gragas baseline report.json --apply", Does: "record what the report holds"},
			{Line: "gragas baseline report.json --check", Does: "fail on more"},
		},
		Writes:   []string{".gragas/baseline.jsonl"},
		Exits:    []model.Word{model.Done, model.Findings, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "baseline <report>",
		Short: "Record today's findings so only new ones fail",
		Long: `Count the findings a report of your own linter run holds, by rule and
file, and record them in .gragas/baseline.jsonl. gragas runs no
linter: the report is a file your run wrote, read through the tool's
plugin. The plan shows the rules of the subject bugs first.

A count only goes down. A report with fewer findings makes the record
smaller; one with more is refused. --new-rules takes in the findings
of rules counted for the first time, and --moved those of a moved
file. A rule counted for the first time needs --findings-owner,
--ticket and --zero-by: who owns its old findings, in which ticket, and the day or
stage by which they are zero. They fill each rule that lacks them and
change none. --check writes nothing and ends with findings where the report
holds more than the record, or fewer, until the record is made smaller.
Run it in CI after the linter.

A linter's own baseline file is never written: where the tool has one,
the plan says the command or setting to use.

  gragas baseline report.json
  gragas baseline report.json --findings-owner team-a --ticket acme/app#12 \\
    --zero-by 2027-06-30 --apply
  gragas baseline report.json --check`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	var req model.CountReport
	var check bool
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req.Name = args[0]
		return s.Exit(s.Baseline(cmd.Context(), cmd, req, check))
	}
	f := c.Flags()
	f.StringVar(&req.Tool, "tool", "", "The tool that wrote the report, where more than one plugin reads reports")
	f.BoolVar(&check, "check", false, "Compare and write nothing; end with findings where the comparison fails")
	f.BoolVar(&req.NewRules, "new-rules", false, "Take in the findings of rules counted for the first time")
	f.BoolVar(&req.Moved, "moved", false, "Take in the findings of files the record does not hold, where one it holds is gone")
	f.StringVar(&req.Owner, "findings-owner", "", "Who owns the old findings of a rule with no way out yet")
	f.StringVar(&req.Ticket, "ticket", "", "Their ticket: owner/repo#N or an https link")
	f.StringVar(&req.ZeroBy, "zero-by", "", "When it is to be zero: a day, YYYY-MM-DD; baseline also takes a stage")
	f.Bool("apply", false, "Write the files")
	c.MarkFlagsRequiredTogether("findings-owner", "ticket", "zero-by")
	for _, other := range []string{"apply", "new-rules", "moved", "findings-owner", "ticket", "zero-by"} {
		c.MarkFlagsMutuallyExclusive("check", other)
	}
	return c
}
