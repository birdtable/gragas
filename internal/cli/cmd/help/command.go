// Package help is the help command's row, which the root joins from the
// generated join_gen.go. The command is cobra's own, which cobra adds to the
// tree as it runs.
package help

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 510

// Row is the one declaration of help (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "help", Order: Order, Spec: true, Context: kit.Anywhere, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Show the help of a command",
		Examples: [2]kit.Example{
			{Line: "gragas help", Does: "list the commands"},
			{Line: "gragas help <command>", Does: "show one command's help"},
		},
		Exits:    []model.Word{model.Done},
		JSONKind: "help",
		Menu:     kit.Menu{Offered: true},
	}
}

// New is no command: cobra adds help itself.
func New(kit.Session) *cobra.Command { return nil }
