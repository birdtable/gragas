package rule

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// newCmd is gragas rule new.
func newCmd(s kit.Session) *cobra.Command {
	var concern, statement, strength, layer string
	var sources []string
	c := &cobra.Command{
		Use:   "new",
		Short: "Add a draft rule to a concern",
		Long: `Add a rule to a concern as a draft: it takes the next number of
its concern, is proposed, and is authored here. The plan is one line
of the concern's file and one entry of history.jsonl. At a terminal the
missing answers are asked, each with the flag that gives it in a
script. --source cites a source for the statement, and may be given more
than once. --layer names the layer of a part's first rule file, where the
part's tag does not imply one.

  gragas rule new
  gragas rule new --concern go.errors --statement "Wrap errors." --strength must --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"writes": "with --apply"},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		part, name, _ := strings.Cut(concern, ".")
		req := model.NewStoredRule{Part: part, Concern: name, Statement: statement, Strength: model.Strength(strength), Sources: sources, Layer: layer}
		return s.Exit(s.RuleNew(cmd.Context(), cmd, req))
	}
	f := c.Flags()
	f.StringVar(&concern, "concern", "", "The concern, as part.concern")
	f.StringVar(&statement, "statement", "", "The rule in one sentence")
	f.StringVar(&strength, "strength", "", "How firmly it binds: must, should or may")
	f.StringArrayVar(&sources, "source", nil, "A source it rests on, by its slug")
	f.StringVar(&layer, "layer", "", "The slug of the layer a new part lies in")
	f.Bool("apply", false, "Write the files")
	return c
}
