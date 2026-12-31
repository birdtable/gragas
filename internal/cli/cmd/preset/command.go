// Package preset is the preset command: it writes every tool's preset from the
// rulebook's bindings. It shows a plan first and writes only with --apply;
// --check writes nothing and is red when a file differs.
package preset

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of the commands.
const Order = 235

// Row is the one declaration of preset (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "preset", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Write every tool's preset from the rulebook's bindings",
		Examples: [2]kit.Example{
			{Line: "gragas preset", Does: "show the preset files that are new or differ"},
			{Line: "gragas preset --check", Does: "name each file that differs, writing nothing"},
		},
		Writes:   []string{"presets/<tool>/ files", "upstream/<tool>.flat.json", ".gragas/presets/<tool>/ files and lock.json in a project", "a built file at the root on a yes"},
		Exits:    []model.Word{model.Done, model.Findings, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var check bool
	c := &cobra.Command{
		Use:   "preset",
		Short: "Write every tool's preset from the rulebook's bindings",
		Long: `Write the preset of each tool of the rulebook from its bindings: the
dry run lists each file that is new or differs and ends on the apply
line. The rulebook's own preset is written again on every run; only a
copy-once file whose mark line you removed is yours and never
overwritten. A second run says there is nothing to write.

In a project, it writes the files the release the lock names places
there: one below .gragas/presets/<tool>/ for each tool whose config
cannot extend an installed build, with its digest in the lock. A file
that is gone is written again, and one someone changed is refused by
name, or with --fresh replaced by the release's after a yes at a
terminal. Where a plugin names a file its tool takes at the root by
itself, preset asks at a terminal whether to add the built file there,
and no is the default. It fetches nothing, and a release that places no file is not
ready.

A rulebook can also hold a list of every entry a tool has, in
upstream/<tool>.flat.json, and coverage and check name each entry no
rule covers. preset keeps a list that is there up to date, and starts
one only where --start-upstream names the tool. A list is written only
where the tool's plugin names the entries that are off too.

--check writes nothing: it names each file that differs, prints how many
it compared, and exits 1 when one differs.

  gragas preset
  gragas preset --apply
  gragas preset --start-upstream <tool>
  gragas preset --check`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		return s.Exit(s.Preset(cmd.Context(), cmd, check))
	}
	f := c.Flags()
	f.BoolVar(&check, "check", false, "Compare and write nothing; end with findings where the comparison fails")
	f.Bool("apply", false, "Write the files")
	f.String("start-upstream", "", "Start the list of one tool's own entries")
	f.Bool("fresh", false, "In a project, replace a changed placed file by the release's, after a yes at a terminal")
	c.MarkFlagsMutuallyExclusive("check", "start-upstream")
	c.MarkFlagsMutuallyExclusive("fresh", "apply")
	c.MarkFlagsMutuallyExclusive("fresh", "check")
	c.MarkFlagsMutuallyExclusive("fresh", "start-upstream")
	return c
}
