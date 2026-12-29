// Package prove is the prove command: it runs the example pairs of the
// rulebook's bindings, each at the path its binding declares, through each
// tool version of the tested set, and writes the proof grid. It shows the
// cases and the file first and writes only with --apply; --show prints the
// last grid and runs nothing.
package prove

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of the commands.
const Order = 250

// Row is the one declaration of prove (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "prove", Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsReport, State: kit.Built,
		Summary: "Run every rule's pairs through its tool and write the proof grid",
		Examples: [2]kit.Example{
			{Line: "gragas prove", Does: "show the cases that would run and the file"},
			{Line: "gragas prove --show", Does: "print the last proof grid, running nothing"},
		},
		Writes:   []string{"proof/grid.json"},
		Exits:    []model.Word{model.Done, model.Findings, model.Declined, model.NotReady, model.Busy},
		JSONKind: "report",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var req model.ProveRequest
	var level string
	c := &cobra.Command{
		Use:   "prove [<id> ...]",
		Short: "Run every rule's pairs through its tool and write the proof grid",
		Long: `Run the example pairs of the rulebook's bindings, each placed at the
path its binding declares, through every tool version of the tested set,
and write the proof grid, proof/grid.json. The dry run shows the cases
that would run and the file, and ends on the apply line. A cell whose
inputs have not changed is kept and not run again; --rerun runs it again.
A cell of a tool this machine cannot run is kept as it stands.

Name rules or parts to prove only theirs: each word is a rule's id or a
part's slug, or an alias of either. The other rules' cells are kept, but a
tool's examples share folders: the folders that hold an example of yours
are run as a run of every rule makes them, and no other. What is left to
prove is said, and a release asks for it: gragas prove --apply.

A tool that loads packages from a folder of the project, such as
node_modules, is run only when --level is given: sandboxed holds it
where this system has a sandbox, and isolated runs what is in the folder
with this account's files and the network. With no --level, cells proved
for such a tool are kept as they stand: they were not checked again, and
the run does not end done. The same holds for a tool whose plugin does
not name the config files it runs as code. An example with a name the
plugin does list is run at the sandboxed level only.

--show prints the last grid and runs nothing. The run ends done when
every cell passes or is reviewed, and findings when a cell failed or
was not run.

  gragas prove
  gragas prove --apply
  gragas prove go.errors --apply
  gragas prove --show`,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		req.Level, req.Only = model.Level(level), args
		req.LevelNamed = cmd.Flags().Changed("level")
		return s.Exit(s.Prove(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.Bool("apply", false, "Write the files")
	f.BoolVar(&req.Force, "rerun", false, "Run every case again, fresh or not")
	f.StringVar(&level, "level", string(model.Isolated), "The run level: isolated or sandboxed")
	f.BoolVar(&req.Show, "show", false, "Print the last grid and run nothing")
	c.MarkFlagsMutuallyExclusive("show", "apply")
	c.MarkFlagsMutuallyExclusive("show", "rerun")
	return c
}
