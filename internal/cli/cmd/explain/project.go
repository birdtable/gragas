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
// rulebook of its own and a pin lies in it or above it, and says whether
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
	if len(args) > 2 {
		return true, s.End(kit.Ending{Word: model.Usage, What: "in a project explain takes at most two words; several rule ids are asked in a rulebook", Next: "gragas explain " + args[0]})
	}
	folder, err := c.Flags().GetString(kit.RulebookFlag)
	if err != nil {
		return true, projectRefused(s, err)
	}
	if folder != "" {
		s.TryRulebook(folder)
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
	next, byPlugin := coreapi.PluginNext(err)
	switch {
	case byPlugin:
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error(), Next: next, Prose: coreapi.PluginProse(err)})
	case errors.As(err, &unknown):
		return s.End(kit.Ending{Word: model.Usage, What: fmt.Sprintf("no rule, path or tool entry %s in this project", unknown.Asked), Next: "gragas tools"})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: cmp.Or(coreapi.ProjectNext(err, "gragas check", s.Line), coreapi.NextOf(err, "gragas check"))})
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
		if len(e.Rules) == 0 && len(e.Undecided) == 0 {
			return fmt.Sprintf("no part covers %s, %s", e.Asked, against(e))
		}
		return fmt.Sprintf("%s: %s apply, %s", e.Asked, model.Plural(len(e.Rules), "rule"), against(e))
	}
	if e.Says != nil && len(model.HeldByOwnCheck(e.Says.ProjectChecks)) > 0 && len(e.Says.HeldBy) == 0 {
		return fmt.Sprintf("%s: held by the project's own check, %s", e.Asked, against(e))
	}
	if e.Says != nil && len(e.Says.HeldBy) == 0 {
		return fmt.Sprintf("%s: no tool enforces it, %s", e.Asked, against(e))
	}
	return fmt.Sprintf("%s: %s, %s", e.Asked, model.Plural(len(e.Observations), "entry"), against(e))
}

// against is what an explanation's answer was held to: the release the lock
// names, or the folder --try-rulebook read in its place.
func against(e model.ProjectExplained) string {
	if e.Unreleased != nil {
		return "against the rulebook folder, not a release"
	}
	return "against release " + e.Release
}

// notes is a note for each line.
func notes(lines []string) []model.Block {
	out := make([]model.Block, len(lines))
	for i, line := range lines {
		out[i] = model.Note{Text: line}
	}
	return out
}

// undecidedNotes is the note of the rules undecided at the path, none when
// there are none.
func undecidedNotes(e model.ProjectExplained) []model.Block {
	if len(e.Undecided) == 0 {
		return nil
	}
	ids := make([]string, len(e.Undecided))
	for i, id := range e.Undecided {
		ids[i] = string(id)
	}
	return []model.Block{model.Note{Text: "no kind is named for " + e.Asked + ", so these rules are undecided: " + strings.Join(ids, ", ")}}
}

// projectLead is the explanation above the closing word: what a rule says, with
// its reasoning and one example pair, a table of the observations, then each
// unmapped or excluded entry's sentence, the links and the tools whose config
// was not read.
func projectLead(e model.ProjectExplained) []model.Block {
	out := kit.Tried(e.Unreleased)
	if e.Rule != "" {
		out = append(out, model.Note{Text: fmt.Sprintf("%s is now %s", e.Asked, e.Rule)})
	}
	out = append(out, ruleBlocks(e.Says)...)
	out = append(out, notes(e.Changes)...)
	out = append(out, notes(e.Levels)...)
	out = append(out, notes(e.Places)...)
	if e.Unit != "" {
		out = append(out, model.Note{Text: "read for " + e.Unit})
	}
	if e.NoProject != "" {
		out = append(out, model.Note{Text: e.NoProject})
	}
	if e.SourceUnasked != "" {
		out = append(out, model.Note{Text: e.SourceUnasked})
	}
	out = append(out, pathBlocks(e)...)
	out = append(append(out, undecidedNotes(e)...), notes(e.Layers)...)
	if len(e.Observations) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "entry", Priority: 9}, {Title: "observed", Priority: 9}, {Title: "layer", Priority: 6}, {Title: "decision", Priority: 5}, {Title: "switch", Priority: 7}}}
		for _, o := range e.Observations {
			t.Rows = append(t.Rows, []string{fmt.Sprintf("%s %s: %s", o.Tool, o.Target, o.Key), word(o), orDash(o.Provenance.Layer), orDash(o.Provenance.Decision), switchOf(o)})
		}
		out = append(out, t)
	}
	for _, o := range e.Observations {
		out = append(out, observedNotes(o)...)
	}
	for _, n := range e.NotRead {
		out = append(out, model.Note{Text: n.Tool + ": the config was not read: " + n.Why})
	}
	if e.Unreleased != nil {
		return append(out, model.Note{Text: against(e)})
	}
	return append(out, model.Note{Text: against(e) + ", which the lock names"})
}

// observedNotes is the notes of one observation, below the table: its sentence,
// why it has no word, its exceptions and its links.
func observedNotes(o model.ObservedEntry) []model.Block {
	var out []model.Block
	if o.Text != "" {
		out = append(out, model.Note{Text: o.Key + ": " + o.Text})
	}
	if len(o.Elsewhere) > 0 {
		out = append(out, model.Note{Text: o.Key + ": " + strings.Join(o.Elsewhere, "; ")})
	}
	if o.Word == "" && o.Reason != "" {
		out = append(out, model.Note{Text: o.Key + ": no word, " + o.Reason})
	}
	for _, x := range o.Except {
		out = append(out, model.Note{Text: o.Key + ": except " + x})
	}
	if o.Suppress != "" {
		out = append(out, model.Note{Text: o.Key + ": suppression for " + o.Suppress})
	}
	if len(o.Takes) > 0 {
		out = append(out, model.Note{Text: o.Key + ": takes the pin's places " + strings.Join(o.Takes, ", ")})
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
	return out
}

// ruleBlocks is what the release says of a rule: its statement and status, its
// reasoning, whether a tool enforces it, and one example pair. None for nil.
func ruleBlocks(t *model.RuleText) []model.Block {
	if t == nil {
		return nil
	}
	old := model.RulebookWords{}
	if t.Rulebook != nil {
		old = *t.Rulebook
	}
	out := []model.Block{model.Heading{Text: string(t.Rule) + " (" + t.Status + ")"}, model.List{Items: lines(marked(t.Statement, old.Statement != ""))}}
	if t.NoTool != "" {
		out = append(out, model.Note{Text: "no tool can judge it: " + t.NoTool})
	}
	if why := reasonLines(t.Reasoning); len(why) > 0 {
		out = append(out, model.Note{Text: marked("reasoning", old.Reasoning != nil)}, model.List{Items: why})
	}
	if t.Rulebook != nil {
		var says []string
		if old.Statement != "" {
			says = lines(old.Statement)
		}
		out = append(out, model.Note{Text: "The rulebook says:"}, model.List{Items: append(append(says, reasonLines(old.Reasoning)...), exampleLines(old)...)})
	}
	out = append(out, ownCheckNotes(t.ProjectChecks)...)
	if len(t.HeldBy) == 0 && len(model.HeldByOwnCheck(t.ProjectChecks)) == 0 {
		out = append(out, model.Note{Text: "no tool enforces this rule: it is read and followed"})
	}
	if t.Pair == nil {
		return append(out, model.Note{Text: "no example: " + t.NoPair})
	}
	from := "the pinned rulebook"
	switch {
	case old.Examples != nil:
		from = "this project's words"
		if len(t.HeldBy) == 0 {
			out = append(out, model.Note{Text: "no tool holds the rule, so nothing proves this project's examples"})
		}
	case t.Pair.Installed != "":
		from = "the installed build " + t.Pair.Installed
	}
	return append(out,
		model.Note{Text: fmt.Sprintf("good, %s of %s", t.Pair.Good.File, from)}, model.List{Items: lines(t.Pair.Good.Text)},
		model.Note{Text: fmt.Sprintf("bad, %s of %s", t.Pair.Bad.File, from)}, model.List{Items: lines(t.Pair.Bad.Text)})
}

// marked is text, saying after it that the project worded it where it did.
func marked(text string, worded bool) string {
	if !worded {
		return text
	}
	return text + " [this project's words]"
}

// exampleLines name the rulebook's example files the project's stand for, and
// those that stay.
func exampleLines(old model.RulebookWords) []string {
	var out []string
	if old.Examples != nil {
		out = append(out, "examples: "+old.Examples.Good+" and "+old.Examples.Bad)
	}
	if len(old.Stay) > 0 {
		out = append(out, "still in force: "+strings.Join(old.Stay, ", "))
	}
	return out
}

// reasonLines are the lines of a rule's reasoning, none for a rule with none.
func reasonLines(r *model.Reasoning) []string {
	if r == nil {
		return nil
	}
	var why []string
	if r.Definition != "" {
		why = lines(r.Definition)
	}
	for _, p := range r.Pros {
		why = append(why, "for: "+strings.Join(lines(p), " "))
	}
	for _, c := range r.Cons {
		why = append(why, "against: "+strings.Join(lines(c), " "))
	}
	if r.Decision != "" {
		why = append(why, "decision: "+r.Decision)
	}
	return why
}

// ownCheckNotes says what the project's checks file says of a rule: the
// command that holds it, why an entry holds nothing, or that it has no effect.
func ownCheckNotes(rows []model.HeldRow) []model.Block {
	var out []model.Block
	held := len(model.HeldByOwnCheck(rows)) > 0
	for _, r := range rows {
		switch {
		case held:
			out = append(out, model.Note{Text: "held by the project's own check: " + r.Command + "; gragas does not run it or prove it" + kit.ByWord(r)})
		case r.State == model.HeldIsMissing:
			out = append(out, model.Note{Text: "not held by the project's own check: " + r.Why})
		case r.State == model.HeldIsNoEffect:
			out = append(out, model.Note{Text: "the project's entry for " + kit.WiredAt(r) + " has no effect: a tool holds the rule"})
		}
	}
	return out
}

// lines are the lines of a text from a release, one item each, for a screen
// writes a line end and a tab inside an item as escapes.
func lines(text string) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\t", "    ")
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

// pathBlocks is a path's answer: the table of the rules that apply, or the
// note that no part of the pin covers it.
func pathBlocks(e model.ProjectExplained) []model.Block {
	if len(e.Rules) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "rule", Priority: 9}, {Title: "status", Priority: 8}, {Title: "bound to", Priority: 9}, {Title: "statement", Priority: 3}}}
		for _, r := range e.Rules {
			t.Rows = append(t.Rows, []string{string(r.Rule), r.Status, holders(r), marked(firstLine(r.Statement), r.Rulebook != nil)})
		}
		return []model.Block{t}
	}
	if e.Subject == model.SubjectPath && len(e.Undecided) == 0 {
		return []model.Block{model.Note{Text: "no part of this project's pin covers " + e.Asked}}
	}
	return nil
}

// holders is who holds a rule of a path as a table cell: its tools, and the
// project's own check where that holds it.
func holders(r model.PathRule) string {
	switch {
	case len(model.HeldByOwnCheck(r.ProjectChecks)) == 0:
		return heldBy(r.HeldBy)
	case len(r.HeldBy) == 0:
		return "the project's own check"
	}
	return heldBy(r.HeldBy) + "; the project's own check"
}

// mostKeys is the keys of one tool a cell names; the JSON document has all.
const mostKeys = 5

// heldBy is who holds a rule as a table cell: each tool with its first keys
// and the count of the rest, or "no tool". A longer cell would pad every row
// of the table out to it.
func heldBy(hs []model.HeldBy) string {
	if len(hs) == 0 {
		return "no tool"
	}
	var parts []string
	for _, h := range hs {
		keys, more := h.Keys, ""
		if n := len(keys) - mostKeys; n > 0 {
			keys, more = keys[:mostKeys], fmt.Sprintf(" and %d more", n)
		}
		parts = append(parts, "tool "+h.Tool+" "+strings.Join(keys, ", ")+more)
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
