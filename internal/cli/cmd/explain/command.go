// Package explain is the explain command: in a rulebook it says what a rule is
// bound to, by the id or an alias it had, or which rules are bound to a tool entry; in a
// project it says how a config line, a rule or a path stands against the
// release the lock names. It reads nothing itself: it asks the session, which
// asks the core, and draws what comes back. The form for a diagnostic is not
// here yet.
package explain

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 230

// Row is the one declaration of explain (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "explain", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Explain a rule or a tool entry by what is bound to it",
		Examples: [2]kit.Example{
			{Line: "gragas explain <id>", Does: "say what a rule is bound to"},
			{Line: "gragas explain <tool> <key>", Does: "say which rules are bound to it"},
		},
		Exits:    []model.Word{model.Done},
		JSONKind: "explain",
	}
}

// long is the help text of the command.
const long = `Says what a rule is bound to: its standing and marks, each binding with
the tool entry, severity, rung and run point, what the proof says
of it and the preset file it is written to. The rule is asked for
by its id or by an alias it had before it was renumbered. With a
tool and an entry key it says which rules are bound to that entry, or that
no rule explains it. In a rulebook several ids may be asked in one
call, which reads the rulebook once: each rule is answered in the order
asked, and an id no rule has refuses the whole call. The page and explorer links are printed where
the rulebook's identity gives a base address, and never guessed. It
reads and changes nothing.

In a project, where a pin and no rulebook is, it says how the project's
effective config stands against the release the lock names: a tool
and its entry key (a config line is named by its key), a rule by id
or alias, or a path. A path names every rule that applies to the file by
the pin's parts and kinds, enforced or not, and says for each which tool
it is bound to by which keys, or that it is bound to none; the file need not exist yet,
so a file can be asked about before it is written. A path no part covers
answers with no rules. Each entry is as-set, tighter, weaker, absent or unmapped, with the
layer and the decision behind it. An entry no rule
explains is unmapped and names its tool. A newer pin changes nothing it says until
the lock follows it. In a project of several packages it answers for
the package of the path asked, else of the working folder, reads each
tool's config as check does there, says which package that is, and
names each package where an entry stands otherwise.

Where a rulebook stands on a base, a rule asked by its id says which
rulebook it comes from, what each one on the way changed and why, and
where its examples were proven at another value. A rule one of them left
out is answered with that rulebook and its reason.

A rule asked for by its id is answered with its statement, its reasoning
and one example pair, also when no tool enforces it. The pair is read
from the installed build only when every file of it is the one the lock
holds, and else from the releases cache. When the cache has no copy of
the pinned release, the release is fetched into it, held to the lock's
fingerprint. Beside that it writes the explain index and the config
cache, which are no record, and nothing else.

  gragas explain <id>
  gragas explain <id> <id> ...
  gragas explain <tool> <key>
  gragas explain <path>`

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use: "explain <id|path|tool key>", Short: Row().Summary, Long: long, Args: words,
		RunE: func(c *cobra.Command, args []string) error { return s.Exit(run(c, s, args)) },
	}
	c.Flags().String(kit.RulebookFlag, "", kit.RulebookUsage)
	return c
}

// several says args asks for several rules by id: more than one word, the
// first of them of a rule id's form, which no tool's name has.
func several(args []string) bool { return len(args) > 1 && coreapi.IsRuleID(args[0]) }

// words takes one or two words, or any number of rule ids.
func words(c *cobra.Command, args []string) error {
	if !several(args) {
		return cobra.RangeArgs(1, 2)(c, args)
	}
	for _, a := range args[1:] {
		if !coreapi.IsRuleID(a) {
			return fmt.Errorf("%q is no rule id: where the first word is one, every word is one", a)
		}
	}
	return nil
}

func run(c *cobra.Command, s kit.Session, args []string) int {
	// an unset variable must not turn the run into one by the release
	if f := c.Flags().Lookup(kit.RulebookFlag); f.Changed && f.Value.String() == "" {
		return s.End(kit.Ending{Word: model.Usage, What: kit.RulebookEmpty})
	}
	if done, code := inProject(c, s, args); done {
		return code
	}
	if c.Flags().Changed(kit.RulebookFlag) {
		return s.End(kit.Ending{Word: model.Usage, What: kit.RulebookOutside})
	}
	var e model.Explained
	var err error
	switch {
	case len(args) == 1:
		e, err = s.ExplainRule(c.Context(), args[0])
	case several(args):
		e, err = s.ExplainRule(c.Context(), args[0], args[1:]...)
	default:
		e, err = s.ExplainEntry(c.Context(), args[0], args[1])
	}
	if err != nil {
		return refused(s, err)
	}
	what := said(e)
	if s.JSON() {
		s.Document(coreapi.ExplainDocument(e))
		return s.End(kit.Ending{Word: model.Done, What: what}) // draws nothing under --json
	}
	return s.End(kit.Ending{Word: model.Done, What: what, Lead: lead(e)})
}

// refused ends the run on a rule that is not there, or a folder that cannot be
// read.
func refused(s kit.Session, err error) int {
	var unknown *coreapi.UnknownRule
	var findings *coreapi.FindingsError
	next, byPlugin := coreapi.PluginNext(err)
	switch {
	case byPlugin:
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error(), Next: next, Prose: coreapi.PluginProse(err)})
	case errors.As(err, &unknown):
		return s.End(kit.Ending{Word: model.Usage, What: err.Error(), Next: "gragas coverage"})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: "gragas version"})
	case errors.Is(err, coreapi.ErrOldForm):
		return s.End(kit.OldForm(err))
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error() + ". explain reads a rulebook", Next: "gragas init"})
	case errors.As(err, &findings):
		return s.End(kit.Ending{Word: model.NotReady, What: err.Error(), Next: "gragas validate"})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the explanation could not be made: " + err.Error(), Steps: model.StepsOf(err)})
}

// said is the sentence beside the closing word.
func said(e model.Explained) string {
	switch {
	case len(e.Rules) == 0 && len(e.LeftOut) > 0:
		return strings.Join(e.LeftOut, "; ")
	case e.Unmapped:
		return fmt.Sprintf("unmapped: no rule explains this entry (%s)", e.Tool)
	case e.Alias != "":
		return fmt.Sprintf("%s is now %s", e.Asked, e.Alias)
	case e.Tool != "":
		return fmt.Sprintf("%s %s is bound by %s", e.Tool, e.Entry, model.Plural(len(e.Rules), "rule"))
	case len(e.Rules) > 1:
		return model.Plural(len(e.Rules), "rule") + " explained"
	}
	r := e.Rules[0]
	return fmt.Sprintf("%s: %s", r.Rule, standing(r))
}

func standing(r model.ExplainedRule) string {
	h := model.Held{Rule: r.Rule, Standing: r.Standing, Marks: r.Marks}
	return h.String()
}

// lead is the explanation above the closing word: for each rule its standing
// and a table of its bindings, then the links.
func lead(e model.Explained) []model.Block {
	var out []model.Block
	if e.Unmapped {
		return []model.Block{model.Note{Text: fmt.Sprintf("no rule of this rulebook binds %s %s", e.Tool, e.Entry)}}
	}
	out = append(out, notes(e.LeftOut)...)
	for _, r := range e.Rules {
		out = append(out, model.Heading{Text: fmt.Sprintf("%s: %s (%s)", r.Rule, standing(r), r.Status)})
		out = append(out, before(r)...)
		if len(r.Bindings) == 0 {
			out = append(out, model.Note{Text: "bound to no tool entry"})
		} else {
			t := model.Table{Columns: []model.Column{{Title: "entry", Priority: 9}, {Title: "severity", Priority: 7}, {Title: "rung", Priority: 5}, {Title: "proof", Priority: 8}, {Title: "preset", Priority: 6}}}
			for _, b := range r.Bindings {
				t.Rows = append(t.Rows, []string{fmt.Sprintf("%s %s: %s", b.Tool, b.Target, b.Key), string(b.Severity), fmt.Sprint(int(b.Rung)), string(b.Proof), orNone(b.Preset)})
			}
			out = append(out, t)
			if c, ok := cells(r.Bindings); ok {
				out = append(out, c)
			}
		}
		var links []string
		if r.Page != "" {
			links = append(links, "page "+r.Page)
		}
		if r.Explorer != "" {
			links = append(links, "explorer "+r.Explorer)
		}
		if len(links) > 0 {
			out = append(out, model.Note{Text: strings.Join(links, ", ")})
		}
	}
	return out
}

// before are the notes of r above its bindings: the id it was asked by where
// that is an old one, in an answer of several, and the reason of a demote.
func before(r model.ExplainedRule) []model.Block {
	var out []model.Block
	if len(r.Rulebooks) > 0 {
		out = append(out, model.Note{Text: "from " + strings.Join(r.Rulebooks, " and ")})
	}
	if r.Asked != "" && r.Asked != string(r.Rule) {
		out = append(out, model.Note{Text: fmt.Sprintf("%s is now %s", r.Asked, r.Rule)})
	}
	if r.NoTool != "" {
		out = append(out, model.Note{Text: "no tool can judge it: " + r.NoTool})
	}
	if r.Demoted != "" {
		out = append(out, model.Note{Text: "demoted to proposed: " + r.Demoted})
	}
	out = append(out, notes(r.Base)...)
	return out
}

// cells is the table of the proof grid's cells behind the bindings' proof:
// each cell of each binding, then each version of its tool the tested set
// names and no cell has, which reads as not run, and what gragas computes, of
// which no pair is run. False when the grid holds
// nothing of any of them, so a rulebook that has proved nothing shows no
// table.
func cells(bs []model.ExplainedBinding) (model.Table, bool) {
	t := model.Table{Columns: []model.Column{{Title: "entry", Priority: 9}, {Title: "version", Priority: 8}, {Title: "result", Priority: 9}, {Title: "level", Priority: 5}, {Title: "rung", Priority: 4}, {Title: "reason", Priority: 7}}}
	for _, b := range bs {
		entry := fmt.Sprintf("%s %s: %s", b.Tool, b.Target, b.Key)
		for _, c := range b.Cells {
			t.Rows = append(t.Rows, []string{entry, c.ToolVersion, string(c.Result), string(c.Level), fmt.Sprint(c.Rung), orDash(string(c.Reason))})
		}
		for _, v := range b.Untested {
			t.Rows = append(t.Rows, []string{entry, v, string(model.TruthNotRun), "-", "-", "not in the grid"})
		}
		if b.OutsideTested {
			t.Rows = append(t.Rows, []string{entry, "-", string(model.TruthNotRun), "-", "-", "tool not in the tested set"})
		}
		if b.Computed {
			t.Rows = append(t.Rows, []string{entry, "-", string(model.TruthNotRun), "-", "-", "computed by gragas, no pair is run"})
		}
	}
	return t, len(t.Rows) > 0
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func orNone(s string) string {
	if s == "" {
		return "not shipped"
	}
	return s
}
