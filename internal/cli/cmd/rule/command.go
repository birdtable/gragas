// Package rule is the rule command: it adds a draft rule, changes its words,
// moves it up and down its life and retires it, each word a plan shown first and
// written only with --apply. A rule is one line of its concern's file, and each
// change is one entry of history.jsonl. A source is recorded by source new and
// cited by --source here, and bind has its own command; a rule's reasoning, its
// tags but the owner and its scopes have none. It lives in a package of its own
// below internal/cli/cmd; the root joins it from the generated join_gen.go.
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
		Then:    []string{"new", "edit", "promote", "demote", "retire"},
		Summary: "Add or change a rule, with its history",
		Examples: [2]kit.Example{
			{Line: "gragas rule new", Does: "add a draft rule"},
			{Line: "gragas rule retire <id>", Does: "retire a rule and keep its id"},
		},
		Writes:   []string{"<layer>/<part>/rules/<concern>.jsonl", "history.jsonl", "ids.lock"},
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
shows a plan and writes only with --apply: the rule's line
in <layer>/<part>/rules/<concern>.jsonl and one entry of
history.jsonl, and a new rule's id in ids.lock where the rulebook has it. A rule is retired, never
deleted, and keeps its id.

  gragas rule new --concern go.errors --statement "Wrap errors." --strength must
  gragas rule edit <rule-id> --strength should --apply
  gragas rule promote <rule-id> --decision <slug> --apply
  gragas rule demote <rule-id> --reason "no source holds" --apply
  gragas rule retire <rule-id> --apply`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	c.AddCommand(newCmd(s), editCmd(s), promoteCmd(s), demoteCmd(s), retireCmd(s))
	return c
}
