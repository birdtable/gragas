// Package status is the status command: it says what applies to a project
// and which versions are in play, from the pin, the rulebook the pin names,
// the files beside the pin and this machine's state file. For a release it
// reads the withdrawn list when the state file's is stale, and the one thing
// it writes is that file. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package status

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 400

// again is the line that runs it again.
const again = "gragas status"

// Row is the one declaration of status.
func Row() kit.Command {
	return kit.Command{
		Name: "status", Order: Order, Spec: true,
		Context: kit.InProject, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Say what applies to this project and which versions are in play",
		Examples: [2]kit.Example{
			{Line: "gragas status", Does: "say it"},
			{Line: "gragas status --json", Does: "as one JSON document"},
		},
		Exits:    []model.Word{model.Done, model.NotReady},
		JSONKind: "status",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Say what applies to this project and which versions are in play",
		Long: `Says what applies to the project the working folder is
in: the rulebook and release its pin names, the rules of
its parts and kinds by standing, with their marks, each
tool of the release's tested set beside the version this
machine last found, and the last fetch. It warns of an
archived rulebook, a withdrawn release, a gragas below
the release's minimum and a lock that holds another
release than the pin. For a release it holds the pin to
the withdrawn list: a list this machine fetched recently
enough speaks as it is, and an older one is read again at
the source and kept in this machine's state file, the one
file status writes. What it cannot establish on this
machine, such as whether the release was withdrawn when
the source cannot be reached, it says is not checked, and
why.

  gragas status
  gragas status --json`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			got, err := s.Status(c.Context())
			if err != nil {
				return s.Exit(ended(s, err))
			}
			return s.Exit(said(s, got))
		},
	}
}

// said ends a run that read the project: done, whatever it warns of.
func said(s kit.Session, p model.ProjectStatus) int {
	end := kit.Ending{Word: model.Done, What: summary(p)}
	if s.JSON() {
		s.Document(coreapi.StatusDoc(p))
		return s.End(end) // draws nothing under --json
	}
	end.Lead = lead(p)
	return s.End(end)
}

// ended ends a run that could not read the project: an open run, a project
// not ready, with the line that cures it (gragas init for no pin), or a read
// that failed.
func ended(s kit.Session, err error) int {
	switch {
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: cmp.Or(coreapi.ProjectNext(err, again, s.Line), "gragas version")})
	}
	if said, ok := errors.AsType[kit.Said](err); ok {
		return s.End(kit.Ending{Word: model.Failed, What: said.What, Steps: said.Steps})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the project could not be read: " + err.Error(), Steps: model.StepsOf(err)})
}

// summary is the sentence beside the closing word.
func summary(p model.ProjectStatus) string {
	rules := 0
	for _, g := range p.Groups {
		rules += len(g.Rules)
	}
	verb := "apply"
	if rules == 1 {
		verb = "applies"
	}
	said := fmt.Sprintf("%s %s, %s, %s not checked", model.Plural(rules, "rule"), verb, model.Plural(len(p.Warnings), "warning"),
		model.Count(len(p.NotChecked)))
	if left := p.RulesLeft; left.NoPlugin > 0 {
		said += fmt.Sprintf(", %s not checked for want of a plugin in the release, %s of them MUST", model.Plural(left.NoPlugin, "rule"), model.Count(left.NoPluginMust))
	}
	if left := p.RulesLeft; left.OtherParts > 0 {
		said += fmt.Sprintf(", %s not for this project's parts, %s of them MUST", model.Plural(left.OtherParts, "rule"), model.Count(left.OtherPartsMust))
	}
	// status opens no plugin, so it cannot look for a tool's command in CI
	if len(p.Tools) > 0 {
		said += ", gragas check tells how many MUST rules are not known to run in CI"
	}
	return said
}

// lead is the listing above the closing word: the warnings first, then the
// project, its rules by standing, its tools, and what was not checked.
func lead(p model.ProjectStatus) []model.Block {
	var out []model.Block
	if len(p.Warnings) > 0 {
		items := make([]string, len(p.Warnings))
		for i, w := range p.Warnings {
			items[i] = "warning: " + w.Msg
		}
		out = append(out, model.Heading{Text: "Warnings"}, model.List{Items: items})
	}
	out = append(out, model.Heading{Text: "Project"}, model.List{Items: []string{
		"pin: " + p.Pin,
		"rulebook: " + p.Rulebook,
		"release: " + toldOf(p.Release),
		"parts: " + words(p.Parts),
		"kinds: " + words(p.Kinds),
		"last fetch: " + toldOf(p.LastFetch),
	}})
	if len(p.Groups) == 0 {
		out = append(out, model.Heading{Text: "Rules"}, model.Note{Text: "No rule of the rulebook applies to these parts and kinds."})
	}
	for _, g := range p.Groups {
		t := model.Table{Columns: []model.Column{{Title: "rule", Priority: 9}, {Title: "marks", Priority: 3}, {Title: "what it says", Priority: 5}}}
		for _, r := range g.Rules {
			t.Rows = append(t.Rows, []string{string(r.ID), marks(r.Marks), r.Statement})
		}
		out = append(out, model.Heading{Text: fmt.Sprintf("%s (%d)", g.Standing, len(g.Rules))}, t)
	}
	out = append(out, kit.HeldBlocks(p.ProjectChecks)...)
	if len(p.Tools) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "tool", Priority: 9}, {Title: "tested", Priority: 5}, {Title: "found here", Priority: 7}}}
		for _, r := range p.Tools {
			t.Rows = append(t.Rows, []string{r.Name, words(r.Tested), found(r)})
		}
		out = append(out, model.Heading{Text: "Tools"}, t)
	}
	if len(p.NotChecked) > 0 {
		out = append(out, model.Heading{Text: "Not checked"}, model.List{Items: append([]string{}, p.NotChecked...)})
	}
	return out
}

// toldOf is a value, or "none" and why.
func toldOf(t model.Told) string {
	if t.Value != nil {
		return *t.Value
	}
	return "none: " + t.Reason
}

// found is the version this machine found of a tool and whether the tested
// set holds it.
func found(r model.StatusTool) string {
	switch {
	case r.Found.Value == nil:
		return "not found: " + r.Found.Reason
	case r.InTested != nil && !*r.InTested:
		return *r.Found.Value + ", not in the tested set"
	}
	return *r.Found.Value
}

// marks are a rule's marks as words, "none" for none.
func marks(m []model.Mark) string {
	w := make([]string, len(m))
	for i, k := range m {
		w[i] = string(k)
	}
	return words(w)
}

// words joins w with commas, "none" for none.
func words(w []string) string {
	if len(w) == 0 {
		return "none"
	}
	return strings.Join(w, ", ")
}
