// Package archive is the archive command: it says in withdrawn.json, at the
// root of this rulebook, that the rulebook is archived and which one takes its
// place, so every project that pins it is told where to go at its next fetch.
// Nothing takes an archive back (A9), so besides --apply it asks for this
// rulebook by name. It lives in a package of its own below internal/cli/cmd;
// the root joins it from the generated join_gen.go.
package archive

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1, after withdraw.
const Order = 311

// Row is the one declaration of archive (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "archive", Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Archive this rulebook in favour of another",
		Examples: [2]kit.Example{
			{Line: "gragas archive <successor>", Does: "show the plan"},
			{Line: "gragas archive <successor> --apply --confirm <this>", Does: "archive it, for good"},
		},
		Writes:   []string{"the withdrawn list", "history.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "archive <successor>",
		Short: "Archive this rulebook in favour of another, for good",
		Long: `Say that this rulebook is archived and which rulebook takes its
place: the successor and today's date in withdrawn.json at the
root of the rulebook, and one history entry. A project that pins
this rulebook is told at its next fetch. Nothing is deleted, and
each release stays as it is.

The rule map rulemap/<successor>.json has to be there, with a row
for each active rule: the rule of the successor it goes to, or the
mark none, with the reason. A rule without a row is refused, and
no row is guessed. After it, release this rulebook, so that the
map is published, and then push withdrawn.json.

An archive is never taken back, so it is written only with --apply
and --confirm naming this rulebook, or at a terminal, with a yes
and its name typed. The same archive again ends done, with nothing
to do; another successor is refused.

  gragas archive team-rules
  gragas archive team-rules --apply --confirm old-rules`,
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"writes": "with --apply and --confirm"},
	}
	var confirm string
	c.RunE = func(cmd *cobra.Command, args []string) error {
		return s.Exit(s.Archive(cmd.Context(), cmd, model.ArchiveRulebook{Successor: args[0]}, confirm))
	}
	c.Flags().StringVar(&confirm, "confirm", "", kit.ConfirmUsage)
	c.Flags().Bool("apply", false, "Write the files")
	return c
}
