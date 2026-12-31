// Package docs is the docs command: it writes the rulebook's pages for a docs
// site into a folder.
package docs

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
const Order = 236

// Row is the one declaration of docs (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "docs", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Write the rulebook's pages for a docs site into a folder",
		Examples: [2]kit.Example{
			{Line: "gragas docs --profile docusaurus --out site/docs", Does: "write the pages into site/docs"},
			{Line: "gragas docs --profile markdown --out pages --json", Does: "write them, and answer as one JSON document"},
		},
		Writes:   []string{"the files of --out that rendering-manifest.json names", "rendering-manifest.json"},
		Exits:    []model.Word{model.Done, model.Findings, model.Declined, model.NotReady, model.Refused},
		JSONKind: "docs",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	var profile, out string
	var accept bool
	c := &cobra.Command{
		Use:   "docs",
		Short: "Write the rulebook's pages for a docs site into a folder",
		Long: `Writes one page per rule, the guide pages, the include files, the
navigation and rendering-manifest.json, in the form the docs host
reads. In a project the rules are those of the pinned release. In
a rulebook they are its own files, and every page is marked
unreleased.

The manifest lists every file the export wrote. The next export
replaces those files, also ones edited by hand, and names the
edited ones. It removes a page whose rule is gone only if nobody
edited it. If another file is where a page has to go, nothing is
written.

Where the profile leaves a field out, an export ends with
findings until that is accepted. --accept-omissions shows the
fields and asks once. The yes is recorded in the manifest and
holds for those fields only.

The link to a rule's docs page that explain shows follows docs_url
alone, whatever the profile.

A Docusaurus site sets numberPrefixParser: false, or it takes a leading
number off a page's id and address.

  gragas docs --profile docusaurus --out site/docs
  gragas docs --profile markdown --out pages --json
  gragas docs --profile markdown --out pages --accept-omissions`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{kit.Writes: kit.WritesBoth},
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		if profile == "" || out == "" {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "docs needs --profile and --out",
				Next: "gragas docs --profile docusaurus --out site/docs"}))
		}
		if accept {
			return s.Exit(s.DocsAccept(cmd.Context(), cmd, profile, out))
		}
		if on, err := cmd.Flags().GetBool("apply"); err == nil && on {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "--apply is the yes to --accept-omissions, and an export needs none",
				Next: "gragas docs --help"}))
		}
		got, err := s.DocsExport(cmd.Context(), profile, out)
		return s.Exit(run(s, got, err))
	}
	f := c.Flags()
	f.StringVar(&profile, "profile", "", "The docs host: "+strings.Join(coreapi.ShippedDocsProfiles(), ", ")+", or your own profiles/<name>.json")
	f.StringVar(&out, "out", "", "The folder to write into")
	f.BoolVar(&accept, "accept-omissions", false, "Show the fields the profile leaves out, and ask to accept that")
	f.Bool("apply", false, "Write the files")
	return c
}

func run(s kit.Session, got model.DocsExport, err error) int {
	switch {
	case errors.Is(err, coreapi.ErrDocsOut):
		return s.End(kit.Ending{Word: model.Usage, What: err.Error()})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrOldForm):
		return s.End(kit.OldForm(err))
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err),
			Next: cmp.Or(coreapi.ProjectNext(err, "gragas docs", s.Line), coreapi.NextOf(err, "gragas docs --help"))})
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error(), Next: "gragas init"})
	case err != nil:
		return s.End(kit.Ending{Word: model.Failed, What: "the pages could not be written: " + err.Error(), Steps: model.StepsOf(err)})
	}
	if s.JSON() {
		s.Document(got)
	}
	if got.Word != model.Done && got.Word != model.Findings {
		return s.End(kit.Ending{Word: got.Word, What: got.Why, Next: got.Hint, Prose: true})
	}
	said := fmt.Sprintf("%s exported, %s written, %d removed", model.Plural(got.Rules, "rule"),
		model.Plural(len(got.Written), "file"), len(got.Removed))
	return s.End(kit.Ending{Word: got.Word, What: said, Lead: lead(got)})
}

// lead is the listing above the closing word: the findings, then the edited
// files that were replaced and the old ones that stay.
func lead(got model.DocsExport) []model.Block {
	var out []model.Block
	if got.NotJudged != "" {
		out = append(out, model.List{Items: []string{got.NotJudged}})
	}
	if len(got.Findings) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "about", Priority: 9}, {Title: "what is wrong", Priority: 9}}}
		for _, f := range got.Findings {
			t.Rows = append(t.Rows, []string{f.Entity, f.Msg})
		}
		out = append(out, model.Heading{Text: "Findings"}, t)
	}
	if len(got.Edited) > 0 {
		out = append(out, model.Heading{Text: "Replaced, though edited by hand"}, model.List{Items: got.Edited})
	}
	if len(got.Left) > 0 {
		out = append(out, model.Heading{Text: "Left, because edited by hand"}, model.List{Items: got.Left})
	}
	return out
}
