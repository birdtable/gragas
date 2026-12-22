// Package upgrade is the upgrade command: it shows the plan of moving a
// project from the release its lock holds to a newer one, both fetched into
// the releases cache from the source its pin names, and writes nothing in the
// project in this build. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package upgrade

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 440

// Row is the one declaration of upgrade (cli.commands.20, .26). It writes
// nothing in the project yet: the plan is shown and the run ends declined.
func Row() kit.Command {
	return kit.Command{
		Name: "upgrade", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Show the plan of moving a project to a newer release of its rulebook",
		Examples: [2]kit.Example{
			{Line: "gragas upgrade", Does: "show the plan"},
			{Line: "gragas upgrade --to 1.2.0", Does: "plan the move to that release"},
		},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "upgrade",
		Short: "Show the plan of moving a project to a newer release of its rulebook",
		Long: `Show the plan of moving a project from the release its lock,
.gragas/lock.json, holds to a newer one of the same rulebook.

The release it moves to is the first of these:
  1. the one installed in the project, as its package manager placed it
  2. the one --to gives
  3. the one the pin, .gragas/pin.json, names, when it is ahead of
     the lock
  4. the newest the pin's source lists and has not withdrawn

An installed build at another release than the one given, or than a
pin that was moved, is refused: gragas installs nothing. A withdrawn
release is refused whichever way it was chosen.

Both releases are fetched from the pin's source into the releases
cache. The one the lock holds is held to the lock, the one the pin
names to its content_hash, and one the project holds no record of to
the fingerprint its tag states. A tag that states none is refused
unless --content-hash gives the hash its maintainer gave you. The
files of an installed build are held to the release they are of. A
source out of reach is not ready.

The plan names the rules that change, the waivers the move re-keys or
leaves without a rule, the checker code that changes and the pin's own
move. The changelog's consumer actions are not shown yet.

This build shows the plan and writes nothing in the project: the run
ends declined. With no newer release it ends done. A release older
than the lock's, or another rulebook, is refused; a project with no
lock is not ready.

  gragas upgrade
  gragas upgrade --to 1.2.0
  gragas upgrade --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return s.Exit(s.Upgrade(cmd.Context(), cmd))
		},
	}
	c.Flags().String("to", "", "The release to upgrade to, when no build of the rulebook is installed")
	c.Flags().String("content-hash", "", "The hash the release's tree must have, t2:<64 hex digits>; a git tag states it in its message, so it is needed only for a tag with no fingerprint line, and for a versions folder, which states none")
	return c
}
