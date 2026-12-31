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
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Say what applies to this project and which versions are in play",
		Long: `Says what applies to the project the working folder is
in: the rulebook and release its pin names, the rules of
its parts and kinds that a tool holds, holds in part, or
leaves to a reader, and those nothing holds, as the last
whole gragas check found them,
how many required rules can fail the project, how many
can't, by cause, and how many are not held now or were not
compared, each
tool of the release's tested set beside the version this
machine last found, and the last fetch. It warns of an
archived rulebook, a withdrawn release, a gragas below
the release's minimum, a lock that holds another release
than the pin, and an installed package that is not the
release the lock records. For a release it holds the pin to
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
			// an unset variable must not turn the run into one by the release
			if f := c.Flags().Lookup(kit.RulebookFlag); f.Changed && f.Value.String() == "" {
				return s.Exit(s.End(kit.Ending{Word: model.Usage, What: kit.RulebookEmpty}))
			}
			folder, err := c.Flags().GetString(kit.RulebookFlag)
			if err != nil {
				return s.Exit(ended(s, err))
			}
			if folder != "" {
				s.TryRulebook(folder)
			}
			got, err := s.Status(c.Context())
			if err != nil {
				return s.Exit(ended(s, err))
			}
			return s.Exit(said(s, got))
		},
	}
	cmd.Flags().String(kit.RulebookFlag, "", kit.RulebookUsage)
	return cmd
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
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: cmp.Or(coreapi.ProjectNext(err, again, s.Line), coreapi.NextOf(err, "gragas version"))})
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
// project, how far its rules are held, its tools, and what was not checked.
func lead(p model.ProjectStatus) []model.Block {
	out := kit.Tried(p.Unreleased)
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
	out = append(out, held(p)...)
	out = append(out, noToolRules(p.Groups)...)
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

// held is how many of the rules that apply are held, and the open ones: what
// the last whole check found, or why there is no count.
func held(p model.ProjectStatus) []model.Block {
	out := []model.Block{model.Heading{Text: "Rules"}}
	switch {
	case len(p.Groups) == 0:
		return append(out, model.Note{Text: "No rule of the rulebook applies to these parts and kinds."})
	case p.Holds == nil:
		return nil
	case p.Holds.Counts == nil:
		return append(out, model.Note{Text: "How many rules hold is " + p.Holds.Reason + ". Run gragas check."})
	}
	n := p.Holds.Counts
	out = append(out, model.List{Items: []string{
		fmt.Sprintf("held by a tool: %d", n.Held),
		fmt.Sprintf("held in part: %d", n.Half),
		readerSaid(n),
		fmt.Sprintf("open: %d", len(n.Open)),
	}})
	out = append(append(out, openRules(n.Open)...), leftOutRules(n.LeftOut)...)
	return append(out, requiredRules(n.Required)...)
}

// requiredRules is how many of the required rules can fail the project, how
// many can't, by cause, and how many are not held or not compared, which check
// can end red on. A waiver is said only where there is one.
func requiredRules(r *model.RequiredHolds) []model.Block {
	if r == nil {
		return []model.Block{model.Note{Text: "The last check did not count how many required rules can fail the project. Run gragas check."}}
	}
	all := r.CanFail + r.Cannot() + r.NotHeld + r.NotCompared
	said := fmt.Sprintf("required rules: %d, of which %d can fail the project and %d can't", all, r.CanFail, r.Cannot())
	if r.NotHeld+r.NotCompared > 0 {
		said = fmt.Sprintf("required rules: %d, of which %d can fail the project, %d can't, %d are not held now and %d were not compared", all, r.CanFail, r.Cannot(), r.NotHeld, r.NotCompared)
	}
	out := []model.Block{model.List{Items: []string{said}}}
	rows := [][]string{}
	add := func(cause string, n int, always bool) {
		if n > 0 || always {
			rows = append(rows, []string{cause, fmt.Sprint(n)})
		}
	}
	add("no check", r.NoCheck, true)
	add("only warns", r.OnlyWarns, true)
	add("no plugin", r.NoPlugin, true)
	add("not proven", r.NotProven, true)
	if by := r.ReaderBy; by != nil {
		add("reader, no tool can", by.NoTool, true)
		add("reader, no check yet", by.NoCheckYet, true)
	} else {
		add("judged by a reader", r.Reader, true)
	}
	add("waived", r.Waived, false)
	return append(out, pairs("a required rule can't fail it for", "rules", rows)...)
}

// readerSaid is how many rules a reader judges, and of them how many no tool
// can judge and how many have no check yet, where the record says.
func readerSaid(n *model.HoldsCounts) string {
	said := fmt.Sprintf("a reader judges: %d", n.Reader)
	switch {
	case n.ReaderBy != nil:
		return said + fmt.Sprintf(" (no tool can: %d, no check yet: %d)", n.ReaderBy.NoTool, n.ReaderBy.NoCheckYet)
	case n.Reader > 0:
		return said + ", not split: run gragas check"
	}
	return said
}

// noToolRules is the table of the rules no tool can judge, with why.
func noToolRules(groups []model.StatusGroup) []model.Block {
	rows := [][]string{}
	for _, g := range groups {
		for _, r := range g.Rules {
			if r.NoTool != "" {
				rows = append(rows, []string{string(r.ID), r.NoTool})
			}
		}
	}
	return pairs("no tool can judge", "why", rows)
}

// openRules is the table of the rules nothing holds.
func openRules(open []model.StatusOpen) []model.Block {
	rows := [][]string{}
	for _, o := range open {
		rows = append(rows, []string{string(o.Rule), o.Why})
	}
	return pairs("open rule", "why", rows)
}

// leftOutRules is the table of the rules left out with no last day.
func leftOutRules(left []model.LeftOutRule) []model.Block {
	rows := [][]string{}
	for _, r := range left {
		where := r.Path
		if r.Note != "" {
			where += " (" + r.Note + ")"
		}
		rows = append(rows, []string{string(r.Rule), where})
	}
	return pairs("left out with no end", "path", rows)
}

// pairs is a table of two columns, nothing where it has no row.
func pairs(first, second string, rows [][]string) []model.Block {
	if len(rows) == 0 {
		return nil
	}
	return []model.Block{model.Table{Columns: []model.Column{{Title: first, Priority: 9}, {Title: second, Priority: 7}}, Rows: rows}}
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

// words joins w with commas, "none" for none.
func words(w []string) string {
	if len(w) == 0 {
		return "none"
	}
	return strings.Join(w, ", ")
}
