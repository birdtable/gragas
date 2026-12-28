// Package source is the source command: it adds a source a rule can cite, as a
// plan shown first and written only with --apply. It lives in a package of its
// own below internal/cli/cmd; the root joins it from the generated join_gen.go.
package source

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 32

// Row is the one declaration of source (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "source", Order: Order, Spec: true, Context: kit.InRulebook, Ends: kit.EndsPlan, State: kit.Built,
		Then:    []string{"new"},
		Summary: "Add a source a rule can cite",
		Examples: [2]kit.Example{
			{Line: "gragas source new", Does: "add a source"},
			{Line: "gragas source new --slug <slug> ... --apply", Does: "write it"},
		},
		Writes:   []string{"sources.jsonl", "history.jsonl"},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "source",
		Short: "Add a source a rule can cite",
		Long: `A source is what a rule's words or its check rest on: a
standard, a guide, a study, an incident, a decision record, a vendor's
document or a decision of your own.

  gragas source new`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	c.AddCommand(newCmd(s))
	return c
}

// newCmd is gragas source new.
func newCmd(s kit.Session) *cobra.Command {
	var slug, kind, title, locator, attribution string
	c := &cobra.Command{
		Use:   "new",
		Short: "Add a source",
		Long: `Add a source the rulebook does not hold yet. The plan is one
line of sources.jsonl and one entry of history.jsonl. At a terminal the
missing answers are asked, each with the flag that gives it in a
script.

  gragas source new
  gragas source new --slug effective-go --source-kind guide --title "Effective Go" --locator https://go.dev/doc/effective_go --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		req := model.NewSource{Slug: slug, Kind: model.SourceKind(kind), Title: title, Locator: locator, Attribution: attribution}
		return s.Exit(s.SourceNew(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&slug, "slug", "", "The name it is cited by")
	f.StringVar(&kind, "source-kind", "", "standard, guide, study, incident, decision-record, vendor-document or own-decision")
	f.StringVar(&title, "title", "", "What it is called")
	f.StringVar(&locator, "locator", "", "Where it is: a URL, an ISBN, a DOI, an RFC or a decision's slug")
	f.StringVar(&attribution, "attribution", "", "Who wrote it")
	f.Bool("apply", false, "Write the files")
	return c
}
