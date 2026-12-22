package explain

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

// inProject runs the project form when the working folder holds no
// rulebook.yaml of its own and a pin lies in it or above it, and says whether
// it did; the code is the run's.
func inProject(c *cobra.Command, s kit.Session, args []string) (bool, int) {
	ctx := c.Context()
	here, err := s.HoldsRulebook(ctx)
	if err != nil {
		return true, projectRefused(s, err)
	}
	if here {
		return false, 0
	}
	pinned, err := s.HoldsPin(ctx)
	if err != nil {
		return true, projectRefused(s, err)
	}
	if !pinned {
		return false, 0
	}
	e, err := s.ExplainProject(ctx, args)
	if err != nil {
		return true, projectRefused(s, err)
	}
	what := projectSaid(e)
	if s.JSON() {
		s.Document(coreapi.ProjectExplainDocument(e))
		return true, s.End(kit.Ending{Word: model.Done, What: what}) // draws nothing under --json
	}
	return true, s.End(kit.Ending{Word: model.Done, What: what, Lead: projectLead(e)})
}

// projectRefused ends the run on a rule or path that is not there, a project
// that is not ready, or a folder that cannot be read.
func projectRefused(s kit.Session, err error) int {
	var unknown *coreapi.UnknownRule
	switch {
	case errors.As(err, &unknown):
		return s.End(kit.Ending{Word: model.Usage, What: fmt.Sprintf("no rule, path or tool entry %s in this project", unknown.Asked), Next: "gragas tools"})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: cmp.Or(coreapi.ProjectNext(err, "gragas check"), "gragas check")})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the explanation could not be made: " + err.Error(), Steps: model.StepsOf(err)})
}

// projectSaid is the sentence beside the closing word: what was asked, how many
// observations it has and the release they are against.
func projectSaid(e model.ProjectExplained) string {
	if len(e.Observations) == 1 && e.Observations[0].Text != "" && e.Subject == model.SubjectEntry {
		return e.Observations[0].Text
	}
	if e.Subject == model.SubjectPath {
		if len(e.Rules) == 0 {
			return fmt.Sprintf("no part covers %s, against release %s", e.Asked, e.Release)
		}
		return fmt.Sprintf("%s: %s apply, against release %s", e.Asked, model.Plural(len(e.Rules), "rule"), e.Release)
	}
	return fmt.Sprintf("%s: %s, against release %s", e.Asked, model.Plural(len(e.Observations), "entry"), e.Release)
}

// projectLead is the explanation above the closing word: a table of the
// observations, then each unmapped or excluded entry's sentence, the links and
// the tools whose config was not read.
func projectLead(e model.ProjectExplained) []model.Block {
	var out []model.Block
	if e.Rule != "" {
		out = append(out, model.Note{Text: fmt.Sprintf("%s is now %s", e.Asked, e.Rule)})
	}
	out = append(out, pathBlocks(e)...)
	if len(e.Observations) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "entry", Priority: 9}, {Title: "observed", Priority: 9}, {Title: "layer", Priority: 6}, {Title: "decision", Priority: 5}, {Title: "switch", Priority: 7}}}
		for _, o := range e.Observations {
			t.Rows = append(t.Rows, []string{fmt.Sprintf("%s %s: %s", o.Tool, o.Target, o.Key), word(o), orDash(o.Provenance.Layer), orDash(o.Provenance.Decision), switchOf(o)})
		}
		out = append(out, t)
	}
	for _, o := range e.Observations {
		if o.Text != "" {
			out = append(out, model.Note{Text: o.Key + ": " + o.Text})
		}
		if o.Word == "" && o.Reason != "" {
			out = append(out, model.Note{Text: o.Key + ": no word, " + o.Reason})
		}
		var links []string
		if o.Page != "" {
			links = append(links, "page "+o.Page)
		}
		if o.Explorer != "" {
			links = append(links, "explorer "+o.Explorer)
		}
		if len(links) > 0 {
			out = append(out, model.Note{Text: o.Key + ": " + strings.Join(links, ", ")})
		}
	}
	for _, n := range e.NotRead {
		out = append(out, model.Note{Text: n.Tool + ": the config was not read: " + n.Why})
	}
	return append(out, model.Note{Text: "against release " + e.Release + ", which the lock names"})
}

// pathBlocks is a path's answer: the table of the rules that apply, or the
// note that no part of the pin covers it.
func pathBlocks(e model.ProjectExplained) []model.Block {
	if len(e.Rules) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "rule", Priority: 9}, {Title: "status", Priority: 8}, {Title: "held by", Priority: 9}, {Title: "statement", Priority: 3}}}
		for _, r := range e.Rules {
			t.Rows = append(t.Rows, []string{string(r.Rule), r.Status, heldBy(r.HeldBy), firstLine(r.Statement)})
		}
		return []model.Block{t}
	}
	if e.Subject == model.SubjectPath {
		return []model.Block{model.Note{Text: "no part of this project's pin covers " + e.Asked}}
	}
	return nil
}

// heldBy is who holds a rule as a table cell: each tool with its keys, or "no
// tool".
func heldBy(hs []model.HeldBy) string {
	if len(hs) == 0 {
		return "no tool"
	}
	var parts []string
	for _, h := range hs {
		parts = append(parts, "tool "+h.Tool+" "+strings.Join(h.Keys, ", "))
	}
	return strings.Join(parts, "; ")
}

// firstLine is the first line of s.
func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// word is the observation as a table cell: the word, or the dash where none
// could be established.
func word(o model.ObservedEntry) string {
	if o.Word == "" {
		return "-"
	}
	return string(o.Word)
}

// switchOf is the overlay and decision that dropped the rule, "-" for none.
func switchOf(o model.ObservedEntry) string {
	if x := o.Provenance.ExcludedBy; x != nil {
		return x.Overlay + " (" + x.Decision + ")"
	}
	return "-"
}
