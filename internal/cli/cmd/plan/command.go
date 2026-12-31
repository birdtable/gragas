// Package plan is the plan command: it says what a newer release, or an edit
// of the pin, would add, drop, tighten and loosen for a project, and writes
// nothing in it. It lives in a package of its own below internal/cli/cmd; the
// root joins it from the generated join_gen.go.
package plan

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 441

// Row is the one declaration of plan.
func Row() kit.Command {
	return kit.Command{
		Name: "plan", Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsReport, State: kit.Built,
		Summary: "Show what a change of the pin or a new release would do",
		Examples: [2]kit.Example{
			{Line: "gragas plan", Does: "what an edit of the pin would change"},
			{Line: "gragas plan --to 1.2.0", Does: "what that release would change"},
		},
		Exits:    []model.Word{model.Done, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "plan",
		Short: "Show what a change of the pin or a new release would do",
		Long: `Show what a change would do to a project's rules before it is made.
It writes nothing in the project, and it fetches a release into the
releases cache as upgrade does.

With --to, or with a pin, .gragas/pin.json, that names another release
than its lock, the change is the move to that release, planned as
upgrade plans it. Without either, the change is the edit of the pin:
the pin as it is, held against the pin committed at HEAD, on the
release the lock names, and planned as preset plans it. Without a
committed pin it is not ready. It does not look for a newer release.
Where the pin lists several rulebooks, --rulebook names the one that
moves, as for upgrade.

Each rule that differs stands under one heading:
  Add      taken after the change and not before
  Drop     taken before the change and not after
  Tighten  should to must, trial to active, or a skip taken away
  Loosen   must to should, active to trial, or a skip put in
  Changed  another setting of a tool, or a skip in other words;
           gragas doesn't know which way is stricter

It names the skips and the project's own lines that stand on a rule the
change moves, and counts the new rules of subjects the pin does not take.

  gragas plan
  gragas plan --to 1.2.0
  gragas plan --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return s.Exit(s.WouldChange(cmd.Context(), cmd))
		},
	}
	c.Flags().String("rulebook", "", "The rulebook of the pin that moves, where the pin lists several")
	c.Flags().String("to", "", "The release to move to")
	return c
}
