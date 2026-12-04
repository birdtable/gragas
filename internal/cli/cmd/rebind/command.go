// Package rebind is the rebind command: it changes a binding of a rule, moving
// it to another entry or changing its value, severity or remedy. A severity
// that loosens needs a decision (S70). It shows a plan first and writes only
// with --apply.
package rebind

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 160

// Row is the one declaration of rebind (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "rebind", Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Move a rule's binding to another tool setting",
		Examples: [2]kit.Example{
			{Line: "gragas rebind <id> --to-key <new>", Does: "show the plan"},
			{Line: "gragas rebind <id> --apply", Does: "carry it out"},
		},
		Writes:   []string{"the concern's rules file, or a record in bindings/ for a borrowed rule", "history.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var req model.RebindRule
	var target, toTarget, toTool, toKey, severity, reason, remedy, value, valueFile, decision string
	var options []string
	var pair int
	var pairPath string
	c := &cobra.Command{
		Use:   "rebind <id>",
		Short: "Move a rule's binding to another tool setting",
		Long: `Change the binding of rule <id> found by --tool, --target and --key:
move it with --to-tool, --to-target or --to-key, or change its
--value or --value-file, --severity, --off-reason, --remedy, --pair or
--pair-path. A move to another entry, a severity that reports less
loudly (off the least), and a value that reports less or that the
tool's scale cannot rank are refused unless --decision names the
decision that says why. The plan shows the tool entries that move and
the standing before and after. A rule the rulebook borrows, a parent's
or an import's, takes only a change that tightens it, as a record in
bindings/; a move or any change that weakens it is refused, naming the
field. Writes only with --apply.

  gragas rebind <id> --tool lint-a --target config --key wrap-errors --to-key wrap
  gragas rebind <id> --apply`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req.ID, req.Target, req.ValueFile = args[0], model.TargetType(target), valueFile
		ch := cmd.Flags().Changed
		req.ToTool, req.ToKey = given(ch("to-tool"), toTool), given(ch("to-key"), toKey)
		req.ToTarget = given(ch("to-target"), model.TargetType(toTarget))
		req.Value = given(ch("value"), kit.Scalar(value))
		req.Severity = given(ch("severity"), model.Severity(severity))
		req.Reason, req.Remedy = given(ch("off-reason"), reason), given(ch("remedy"), remedy)
		if ch("option") {
			opts, err := kit.Options(options)
			if err != nil {
				return fmt.Errorf("read options: %w", err)
			}
			req.Options = opts
		}
		req.Pair, req.PairPath = pairFlags(ch, pair, pairPath)
		if ch("decision") {
			req.Why = &model.Why{Cite: decision}
		}
		return s.Exit(s.Rebind(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&req.Tool, "tool", "", "The tool's slug, as gragas tools shows")
	f.StringVar(&target, "target", "", "The target type, such as config or source")
	f.StringVar(&req.Key, "key", "", "The tool's entry")
	f.StringVar(&toTool, "to-tool", "", "Move it to this tool")
	f.StringVar(&toTarget, "to-target", "", "Move it to this target type")
	f.StringVar(&toKey, "to-key", "", "Move it to this entry")
	f.StringVar(&value, "value", "", "The entry's value: true, false, a number or a word")
	f.StringVar(&valueFile, "value-file", "", "A YAML file, from the repository's root, whose one document is the entry's value, such as a mapping")
	c.MarkFlagsMutuallyExclusive("value", "value-file")
	f.StringArrayVar(&options, "option", nil, "An option of the entry, name=value; a name given twice, or spelled name[]=value, holds a list")
	f.StringVar(&severity, "severity", "", "How loudly the tool reports it: error, warning or info, or off")
	f.StringVar(&reason, "off-reason", "", "Why the entry is off, required with --severity off")
	f.StringVar(&remedy, "remedy", "", "The tool's fixer, shown and never run")
	f.IntVar(&pair, "pair", 0, "The number of the pair that proves it; 0 for none")
	f.StringVar(&pairPath, "pair-path", "", "Where the pair stands in the fixture, a relative path; empty for none")
	f.StringVar(&decision, "decision", "", "The slug of a decision the book holds")
	f.Bool("apply", false, "Write the files")
	return c
}

// given is v for a flag the line gave, and nil for one it left out, so the
// request changes only the fields named.
func given[T any](changed bool, v T) *T {
	if !changed {
		return nil
	}
	return &v
}

// pairFlags are the pair and the pair path the line gave, each nil when it
// left the flag out, so the rebind leaves that field as it is.
func pairFlags(changed func(string) bool, pair int, pairPath string) (*int, *string) {
	var n *int
	var at *string
	if changed("pair") {
		n = &pair
	}
	if changed("pair-path") {
		at = &pairPath
	}
	return n, at
}
