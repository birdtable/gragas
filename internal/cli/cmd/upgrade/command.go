// Package upgrade is the upgrade command: it shows the plan of moving a
// project's lock from the release it holds to the release its pin names,
// both read from the releases cache, and writes nothing in this build. It
// lives in a package of its own below internal/cli/cmd; the root joins it
// from the generated join_gen.go.
package upgrade

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 440

// Row is the one declaration of upgrade (cli.commands.20, .26). It writes
// nothing yet: the plan is shown and the run ends declined.
func Row() kit.Command {
	return kit.Command{
		Name: "upgrade", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Show the plan of moving a project's lock to the release its pin names",
		Examples: [2]kit.Example{
			{Line: "gragas upgrade", Does: "show the plan"},
			{Line: "gragas upgrade --json", Does: "the plan as JSON"},
		},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	return &cobra.Command{
		Use:   "upgrade",
		Short: "Show the plan of moving a project's lock to the release its pin names",
		Long: `Show the plan of moving the project's lock, .gragas/lock.yaml, from
the release it holds to the release its pin, .gragas/pin.yaml, names:
the rules that change, the waivers the move re-keys or leaves without
a rule, and the checker code that changes; the changelog's consumer
actions are not shown yet. Both releases are read from the releases
cache, each held to the pin's content_hash or the lock's bundle_digest
as every reading command holds it; nothing is fetched, so run gragas fetch
--apply first to bring the pin's release.

This build shows the plan and writes nothing: the run ends declined.
A lock that already holds the pin's release ends done. A lock that
holds a newer release than the pin names, or another rulebook, is
refused; a project with no lock is not ready.

  gragas upgrade
  gragas upgrade --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return s.Exit(s.Upgrade(cmd.Context(), cmd))
		},
	}
}
