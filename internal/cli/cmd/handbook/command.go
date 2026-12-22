// Package handbook is the handbook command: it lists the chapters gragas
// carries about itself, or prints one. The root joins it from the generated
// join_gen.go.
package handbook

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the command table: beside docs, which exports
// the chapters.
const Order = 238

// Row is the one declaration of handbook (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "handbook", Order: Order, Spec: true, Context: kit.Anywhere, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Read gragas's handbook",
		Examples: [2]kit.Example{
			{Line: "gragas handbook", Does: "list the chapters"},
			{Line: "gragas handbook pinning-a-release", Does: "read one chapter"},
		},
		Exits:    []model.Word{model.Done},
		JSONKind: "handbook",
		Menu:     kit.Menu{Offered: true},
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	return &cobra.Command{
		Use:   "handbook [chapter]",
		Short: Row().Summary,
		Long: `The handbook is how gragas works, in chapters, carried in the
program: it needs no rulebook, no project and no network. Without a
chapter it lists them; with one it prints it. --json gives the same
as one JSON document. It reads and changes nothing.

  gragas handbook
  gragas handbook pinning-a-release
  gragas handbook --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			return s.Exit(run(s, name))
		},
	}
}

func run(s kit.Session, name string) int {
	got, ok, err := s.Handbook(name)
	if err != nil {
		return s.End(kit.Ending{Word: model.Failed, What: "the handbook could not be read: " + err.Error(), Steps: model.StepsOf(err)})
	}
	if !ok {
		names := make([]string, len(got.Chapters))
		for i, c := range got.Chapters {
			names[i] = c.Name
		}
		if s.JSON() {
			s.Document(got)
		}
		return s.End(kit.Ending{Word: model.Usage, What: fmt.Sprintf("there is no chapter %q. The chapters are listed above", name),
			Next: "gragas handbook", Lead: []model.Block{model.List{Items: names}}})
	}
	if name != "" {
		c := got.Chapters[0]
		if s.JSON() {
			s.Document(got)
		} else {
			for l := range strings.SplitSeq(c.Text, "\n") {
				s.Say(l)
			}
		}
		return s.End(kit.Ending{Word: model.Done, What: "that was the chapter " + c.Name})
	}
	t := model.Table{Columns: []model.Column{{Title: "Chapter", Priority: 9}, {Title: "About", Priority: 7}}}
	for _, c := range got.Chapters {
		t.Rows = append(t.Rows, []string{c.Name, c.Title})
	}
	return kit.EndListing(s, got, model.Plural(len(got.Chapters), "chapter")+"; read one with gragas handbook <chapter>",
		[]model.Block{model.Heading{Text: "gragas handbook"}, t})
}
