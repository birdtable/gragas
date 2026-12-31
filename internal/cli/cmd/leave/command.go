// Package leave is the leave command: it takes out of a project what gragas
// wrote there. It lives in a package of its own below internal/cli/cmd; the
// root joins it from the generated join_gen.go.
package leave

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 445

// Row is the one declaration of leave (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "leave", Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Take what gragas wrote out of a project",
		Examples: [2]kit.Example{
			{Line: "gragas leave", Does: "show what would go and what stays"},
			{Line: "gragas leave --keep-settings --apply", Does: "leave, and keep the linters' settings"},
		},
		Writes:   []string{"the files gragas wrote in the project, which it removes", "with --keep-settings, the placed files, without gragas's line at their top"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var keep bool
	c := &cobra.Command{
		Use:   "leave",
		Short: "Take what gragas wrote out of a project",
		Long: `Take out of this project the files gragas wrote in it. Without --apply
it shows the plan and writes nothing.

A file goes only where it is as gragas wrote it: a placed file by its
digest in the lock, a record by reading whole in gragas's own format.
Every other file stays, and the plan says why. A link is never
followed, and no folder is removed: the plan names the ones it leaves
empty.

The plan names what is lost with the records: each skip and level of
the pin with its reason, the old findings and the history. Where git
has no copy of a record as it is now, the plan says it is gone for
good. The history goes too, so no line of it records this yes.

The lines you wrote for gragas, in a linter's config, a task or a CI
file, are yours to take out: the plan lists them. A linter whose config
still names a file that is gone fails until you do.

--keep-settings keeps the linters' placed files where they are,
without gragas's line at their top, so your linters go on as they are.

The projects in folders below this one stay as they are. So do the
releases kept on this machine, your own settings and the plugins you
approved. Nothing is fetched and no plugin is started.

A project gragas never wrote in, or has left, ends done with nothing to
do. One with a record and no lock, or a lock that does not read, is
refused: the lock says which files are gragas's.

  gragas leave
  gragas leave --apply
  gragas leave --keep-settings --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		return s.Exit(s.Leave(cmd.Context(), cmd, keep))
	}
	f := c.Flags()
	f.BoolVar(&keep, "keep-settings", false, "Keep the linters' placed files, without gragas's line at their top")
	f.Bool("apply", false, "Write the files")
	return c
}
