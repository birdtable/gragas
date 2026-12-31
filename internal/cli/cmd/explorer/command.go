// Package explorer is the explorer command: it writes the explorer for a
// rulebook into a folder.
package explorer

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of the commands.
const Order = 237

// Row is the one declaration of explorer (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "explorer", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Write the explorer for this rulebook into a folder",
		Examples: [2]kit.Example{
			{Line: "gragas explorer --packaging standalone --out site", Does: "write one page that opens from the folder"},
			{Line: "gragas explorer --packaging iframe --out public/rules", Does: "write it with its data beside the page"},
		},
		Writes:   []string{"the files of --out that rendering-manifest.json names", "rendering-manifest.json"},
		Exits:    []model.Word{model.Done, model.Refused, model.NotReady},
		JSONKind: "explorer",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var packaging, out string
	c := &cobra.Command{
		Use:   "explorer",
		Short: "Write the explorer for this rulebook into a folder",
		Long: `Writes the explorer with the rulebook's rules in it. In a project
the rules are those of the pinned release. In a rulebook they are
its own files, and every page says that they are unreleased.

standalone is one page that opens from the folder. iframe has its
data beside the page, for a site that serves the folder.
element has a script and its data, and no page: serve the
folder, load gragas-element.js with a module script, and set
src of <gragas-explorer> to the folder's URL, ending in "/".

The manifest lists every file the write made. The next write
replaces those files, also ones edited by hand, and names the
edited ones. If another file is where one has to go, nothing is
written.

  gragas explorer --packaging standalone --out site
  gragas explorer --packaging iframe --out public/rules
  gragas explorer --packaging standalone --out site --json`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{kit.Writes: kit.WritesAlways},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		if packaging == "" || out == "" {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "explorer needs --packaging and --out",
				Next: "gragas explorer --packaging standalone --out site"}))
		}
		got, err := s.ExplorerExport(cmd.Context(), packaging, out)
		return s.Exit(run(s, got, err))
	}
	f := c.Flags()
	f.StringVar(&packaging, "packaging", "", "The form of the explorer: "+strings.Join(coreapi.ExplorerPackagings(), ", "))
	f.StringVar(&out, "out", "", "The folder to write into")
	return c
}

func run(s kit.Session, got model.ExplorerExport, err error) int {
	switch {
	case errors.Is(err, coreapi.ErrPackaging), errors.Is(err, coreapi.ErrDocsOut):
		return s.End(kit.Ending{Word: model.Usage, What: err.Error(), Next: "gragas explorer --help"})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err),
			Next: cmp.Or(coreapi.ProjectNext(err, "gragas explorer", s.Line), coreapi.NextOf(err, "gragas explorer --help"))})
	case errors.Is(err, coreapi.ErrOldForm):
		return s.End(kit.OldForm(err))
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error(), Next: "gragas init"})
	case err != nil:
		return s.End(kit.Ending{Word: model.Failed, What: "the explorer could not be written: " + err.Error(), Steps: model.StepsOf(err)})
	}
	if s.JSON() {
		s.Document(got)
	}
	if got.Word != model.Done {
		return s.End(kit.Ending{Word: got.Word, What: got.Why, Next: got.Hint, Prose: true})
	}
	said := fmt.Sprintf("%s written, %d removed", model.Plural(len(got.Written), "file"), len(got.Removed))
	if len(got.Releases) > 0 {
		var shown []string
		for _, r := range got.Releases {
			shown = append(shown, r.Rulebook+" "+r.Version)
		}
		said += "; the page shows the rules of the pinned releases " + strings.Join(shown, ", ")
	} else if got.Released {
		said += "; the page shows the rules of the pinned release " + got.Version
	} else {
		said += "; the page shows the rules of the working files, unreleased"
	}
	return s.End(kit.Ending{Word: got.Word, What: said, Lead: lead(got)})
}

// lead is the listing above the closing word: the edited files that were
// replaced and the old ones that stay.
func lead(got model.ExplorerExport) []model.Block {
	var out []model.Block
	if got.OverInline {
		most := model.InlineDataLimit >> 20
		out = append(out, model.Note{Text: fmt.Sprintf("The data in this page passes %d MiB. With --packaging element or iframe it goes into files beside the page.", most)})
	}
	if len(got.Edited) > 0 {
		out = append(out, model.Heading{Text: "Replaced, though edited by hand"}, model.List{Items: got.Edited})
	}
	if len(got.Left) > 0 {
		out = append(out, model.Heading{Text: "Left, because edited by hand"}, model.List{Items: got.Left})
	}
	return out
}
