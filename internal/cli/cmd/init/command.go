// Package initcmd is the init command's row, which the root joins from the
// generated join_gen.go. The command itself is the root's still, drawn through
// the one method of Root.
package initcmd

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 390

// Root is what init asks of the root's session: the command, which sets up a
// project or a rulebook over the root's own plan and questions.
type Root interface {
	InitCommand() *cobra.Command
}

// Row is the one declaration of init (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "init", Order: Order, Spec: true, Context: kit.Anywhere, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Set up a project or a rulebook",
		Examples: [2]kit.Example{
			{Line: "gragas init --kind rulebook", Does: "show the plan for a rulebook"},
			{Line: "gragas init --kind rulebook --apply", Does: "write it"},
		},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		JSONKind: "plan",
		Writes: []string{
			"the pin, the lock, the .gragas/presets/<tool>/ files, the state file, its .gragas/.gitignore and .gragas/.gitattributes where one is missing and the history line of a project, a built file at the root on a yes",
			"the release placed in the releases cache, then verified before any use (a mismatch is discarded), outside the folder, a dry run too",
			"rulebook.json, the table files, the first part's rule file, .gitattributes and the first line of history.jsonl of a rulebook",
		},
	}
}

// New is the root's init command; none for a session that is not the root's,
// and the root's
// test of the tree against the registry holds it never to be.
func New(s kit.Session) *cobra.Command {
	root, ok := s.(Root)
	if !ok {
		return nil
	}
	return root.InitCommand()
}
