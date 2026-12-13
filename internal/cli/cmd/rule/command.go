// Package rule is the rule command: it adds a draft rule, changes its words
// and retires it, each word a plan shown first and written only with --apply.
// A rule is one line of rules.jsonl, and each change is one entry of
// history.jsonl; the words of a rule's reasoning, its tags, scopes, sources and
// bindings have commands of their own. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package rule

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 30

// Row is the one declaration of rule (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "rule", Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		// the family is spec 15.1's eleven words; this package carries new, edit and retire
		// over the store, and the root joins the others to it
		Then:    []string{"new", "edit", "replace", "retire", "restore", "renumber", "promote", "demote", "confirm", "exclude", "include"},
		Summary: "Add or change a rule, with its history",
		Examples: [2]kit.Example{
			{Line: "gragas rule new", Does: "add a draft rule"},
			{Line: "gragas rule retire <id>", Does: "retire a rule and keep its id"},
		},
		Writes:   []string{"rules.jsonl", "history.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "rule",
		Short: "Add or change a rule, with its history",
		Long: `Every change to a rule goes through one of these words. Each
shows a plan and writes only with --apply: one line of
rules.jsonl and one entry of history.jsonl. A rule is retired,
never deleted, and keeps its id.

  gragas rule new --concern go.errors --statement "Wrap errors." --strength must
  gragas rule edit go.errors.1 --strength should --apply
  gragas rule retire go.errors.1 --apply`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	c.AddCommand(newCmd(s), editCmd(s), retireCmd(s))
	return c
}
