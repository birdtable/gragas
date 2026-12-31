// Package run is the seam a plan command ends through (S43, A9; architecture 5,
// step 6b): the one form of the dry run, the question at a terminal and
// the apply, written over a Host the root implements. It holds no command and
// no cobra: the root says whether the command takes the flag and whether it was
// given, so a command package never reaches the root to run a plan.
package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// ApplyFlag is the one yes (A42): the flag that applies a plan, and the
// answer to the form's question when nobody is there to give it.
const ApplyFlag = "--apply"

// A Form is the one question a plan command asks at a terminal, with the
// flag that answers it in a script (cli.environment.14). Build it with
// NewForm.
type Form struct {
	question, flag string
}

// NewForm is the form of the command at path that asks question and is
// answered by flag. A flag the command does not take (takes false) is
// refused: a form never names an answer its command lacks.
func NewForm(takes bool, path, question, flag string) (Form, error) {
	name, ok := strings.CutPrefix(flag, "--")
	if !ok || name == "" || !takes {
		return Form{}, fmt.Errorf("the question %q names %s, which %s does not take", question, flag, path)
	}
	return Form{question: question, flag: flag}, nil
}

// Prompt is the question as it is asked, with its flag beside it.
func (f Form) Prompt() string { return f.question + " (" + f.flag + " answers it in a script)" }

// Flag is the flag that answers the question.
func (f Form) Flag() string { return f.flag }

// Changer is what the form runs: core/api's Change.
type Changer interface {
	Preview(ctx context.Context) (coreapi.Outcome, bool)
	Apply(ctx context.Context, agreed model.Digest) coreapi.Outcome
}

// A Closer is a Changer whose applied run says more than the files it wrote:
// what it left, added to the closing words, and the next line to run. ""
// says nothing more; plugin upgrade is one.
type Closer interface {
	Closing() (what, next string)
}

// presetsUnwritten is what a change that binds a tool no plugin writes a
// preset for says after it applies.
type presetsUnwritten interface{ PresetsUnwritten() []string }

// An Ending is how a run ends: its closing word, what happened and the next
// line to run. Steps is a refusal's fix, one line a step, in place of Next.
// Prose is whether either is advice; left out, it is a line to type.
type Ending struct {
	Word       model.Word
	What, Next string
	Steps      []string
	Prose      bool
}

// A Host is what the root gives a plan: the screen, the diagnostics, the
// terminal's question and the record of what the run wrote.
type Host interface {
	// Say writes a line before the closing screen; it writes nothing under --json.
	Say(line string)
	// Diag writes a labelled line to the diagnostics.
	Diag(label, msg string)
	// Fault writes why a run failed to the diagnostics, a line for each error
	// our code joined.
	Fault(err error)
	// Die ends a run that cannot go on, and returns its exit code.
	Die(msg string) int
	// End draws the lead blocks and the closing word, and returns the exit code.
	End(e Ending, lead ...model.Block) int
	// Ask puts the question to the person and returns the answer.
	Ask(ctx context.Context, prompt string) (string, error)
	// SetChanges replaces the lines the answer says the run changed.
	SetChanges(lines []string)
	// AddChanges appends to them.
	AddChanges(lines []string)
	// MarkApplied says the run applied.
	MarkApplied()
}

// A Plan is one plan command's run of the form.
type Plan struct {
	// Path is the command's path, for a refusal that names it.
	Path string
	// Takes is whether the command takes --apply, and Applying whether it was given.
	Takes, Applying bool
	// OnlyAsked is a plan whose yes is answered at a terminal and by no flag,
	// as --fresh's: it names no line that applies it.
	OnlyAsked bool
	Change    Changer
	// Next is the command line with --apply, the line a declined run ends on.
	Next string
	// Upgrade is how upgrade is typed where the folder needs the subject said,
	// else "": a shown plan's next line.
	Upgrade string
	// Rulebook is the rulebook of the pin a shown plan was asked of by name,
	// "" for none; Look writes it in the line that applies a move.
	Rulebook string
	// Held is whether a word of Next holds a listed name that Next, quoted, may
	// not show to Mask.
	Held bool
	// Ask is whether a person can answer, so not under --json, in CI or off a
	// terminal.
	Ask bool
	// Here is the working folder, which a line naming a file is pasted in.
	Here model.Root
	// Line is argv as one line to paste, or an error where no line carries it.
	Line func(argv []string) (string, error)
	// Name is the thing a step that is hard to take back is about, which is
	// asked for besides the yes (cli.commands.3): typed at a terminal, or given
	// by --confirm, whose words are Confirmed. What says what it is, as
	// "release". "" for a plan a history entry reverses, which asks once.
	Name, What, Confirmed string
	// Hard is why the name is asked for, a clause in small letters; "" says
	// the step cannot be taken back.
	Hard string
	// Mask hides the listed names in a text that is drawn; nil hides nothing.
	// What is applied, digested or compared is never masked.
	Mask func(string) string
}

// answerer is a Changer whose plan may hold something a yes to it alone doesn't
// take: why, "" for a plan that holds none, and the way on, a line to type or
// with advice words to act on. core/api's Change is one.
type answerer interface {
	Unanswered() (why, next string, advice bool)
}

// confirmer is a Changer that takes the name a person gave for what it
// removes, which its apply holds to its own: core/api's Change.
type confirmer interface{ Confirm(name string) }

// sayWaiting has a change that waits for the root lock say so.
func sayWaiting(h Host, change Changer) {
	if w, ok := change.(interface{ OnWaiting(func()) }); ok {
		w.OnWaiting(func() { h.Diag("waiting: ", "another gragas run holds the lock on this folder; waiting for it to end") })
	}
}

// Run runs p's change through the form and returns the exit code:
//
//   - with --apply the change is applied, the lock taken before the plan is
//     made, so plan and apply see one tree (store.consistency.1);
//   - without it the plan is shown. When nobody can answer, nothing is asked
//     (cli.environment.8): the plan prints, then the one footer naming the
//     flag, then "declined", exit 6 (cli.look.6);
//   - at a terminal the form asks once. A yes applies the plan shown and no
//     other: the plan is made again under the lock, and one that moved while
//     the person read is shown again and asked of again. Anything else, or
//     the end of the input, is "declined". A plan with a line the names list
//     hides is shown and not asked of: it ends "declined" too. So does one
//     with something a yes to it alone doesn't take (answerer).
//
// No lock is held while a person reads: the change takes it inside Apply and
// puts it back before it answers.
func Run(ctx context.Context, h Host, p Plan) int {
	f, err := NewForm(p.Takes, p.Path, "apply?", ApplyFlag)
	if err != nil {
		return h.Die(err.Error())
	}
	sayWaiting(h, p.Change)
	if p.Applying {
		return applying(ctx, h, p)
	}
	out, ok := p.Change.Preview(ctx)
	out, ok = askedRoots(ctx, h, p, out, ok)
	if !ok {
		return endOutcome(h, p, out)
	}
	if !p.Ask {
		return unasked(h, p, out.Plan, f.flag)
	}
	out, ended, code := askedFirst(ctx, h, p, out)
	if ended {
		return code
	}
	for {
		blocks, hidden := p.planBlocks(out.Plan)
		show(h, blocks)
		if end, open := p.unanswered(); open {
			h.SetChanges(p.wouldWrite(out.Plan))
			return h.End(end)
		}
		if why := p.unaskable(hidden); why != "" {
			h.SetChanges(p.wouldWrite(out.Plan))
			return h.End(p.declined(why), p.footer(f.flag)...)
		}
		answer, err := h.Ask(ctx, p.prompt(f))
		if err != nil && !errors.Is(err, io.EOF) {
			return h.End(Ending{Word: model.Failed, What: "the answer could not be read: " + err.Error(), Steps: model.StepsOf(err)})
		}
		if !yes(answer) || err != nil {
			h.SetChanges(p.wouldWrite(out.Plan))
			return h.End(p.declined("nothing was changed"), p.footer(f.flag)...)
		}
		if end, ok := typed(ctx, h, p, out.Plan); !ok {
			return end
		}
		out = p.Change.Apply(ctx, out.Plan.Digest)
		if !out.Moved {
			return endApplied(h, p, out)
		}
		h.Say("The plan changed while you read it, and nothing was written. This is the plan now:")
	}
}

// unasked ends a run that nobody is asked in: with the plan shown, and the flag
// that applies it or what the plan still wants a yes to.
func unasked(h Host, p Plan, plan model.Plan, flag string) int {
	h.SetChanges(p.wouldWrite(plan))
	blocks, _ := p.planBlocks(plan)
	if end, open := p.unanswered(); open {
		return h.End(end, blocks...)
	}
	what := "nothing was changed"
	if p.OnlyAsked {
		what += ": --fresh replaces a file only after a yes at a terminal"
	}
	return h.End(p.declined(what), append(blocks, p.footer(flag)...)...)
}

// prompt is the question asked of p: f's, with no flag beside it where no flag
// answers it.
func (p Plan) prompt(f Form) string {
	if p.OnlyAsked {
		return f.question
	}
	return f.Prompt()
}

// footer is the block that names the flag a plan is applied by, none where no
// flag applies it.
func (p Plan) footer(flag string) []model.Block {
	if p.OnlyAsked {
		return nil
	}
	return []model.Block{model.DryRunFooter{Flag: flag}}
}

// applying runs p given --apply: a plan that names what it removes is
// applied only when --confirm gave that name, and ends declined otherwise.
func applying(ctx context.Context, h Host, p Plan) int {
	if p.Name != "" && p.Confirmed != p.Name {
		return unconfirmed(ctx, h, p)
	}
	confirm(p, p.Confirmed)
	return endApplied(h, p, p.Change.Apply(ctx, ""))
}

// typed asks for the name of what p removes, after the yes, and ends the run
// declined unless the person types it: ok is true with the change confirmed,
// and at once for a plan that names nothing, which asks only the yes.
func typed(ctx context.Context, h Host, p Plan, shown model.Plan) (int, bool) {
	if p.Name == "" {
		return 0, true
	}
	why := p.hard()
	answer, err := h.Ask(ctx, strings.ToUpper(why[:1])+why[1:]+". Type the "+p.What+" to go on: ")
	if err != nil && !errors.Is(err, io.EOF) {
		return h.End(Ending{Word: model.Failed, What: "the answer could not be read: " + err.Error(), Steps: model.StepsOf(err)}), false
	}
	if strings.TrimSpace(answer) != p.Name || err != nil {
		h.SetChanges(p.wouldWrite(shown))
		return h.End(p.declined("the name typed was not " + p.masked(p.Name) + " and nothing was changed")), false
	}
	confirm(p, p.Name)
	return 0, true
}

// unconfirmed ends a run given --apply without --confirm naming what it
// removes: declined, naming the name, with nothing written. The plan is made
// first, so a plan with nothing to do still ends done, and a refusal refused.
func unconfirmed(ctx context.Context, h Host, p Plan) int {
	out, ok := p.Change.Preview(ctx)
	if !ok {
		return endOutcome(h, p, out)
	}
	name := p.What + " " + p.masked(p.Name)
	what := p.hard() + ", and --confirm did not name the " + name + ": nothing was changed"
	if p.Confirmed != "" {
		what = p.hard() + ", and --confirm named " + p.masked(p.Confirmed) + ", not the " + name + ": nothing was changed"
	}
	h.SetChanges(p.wouldWrite(out.Plan))
	blocks, _ := p.planBlocks(out.Plan)
	return h.End(p.declined(what), blocks...)
}

// hard is why p asks for a name, as a clause.
func (p Plan) hard() string {
	if p.Hard != "" {
		return p.Hard
	}
	return "this cannot be taken back"
}

// confirm hands the change the name given for what it is about.
func confirm(p Plan, name string) {
	if c, ok := p.Change.(confirmer); ok && p.Name != "" {
		c.Confirm(name)
	}
}

// yes is an answer that applies: y or yes, in any case.
func yes(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}

// noted is a Changer whose plan held words about what it places: core/api's
// Change is one.
type noted interface{ Notes() []string }

// sayNotes says the notes of a run that showed no plan: one given --apply, or
// one with nothing to write.
func sayNotes(h Host, p Plan) {
	n, ok := p.Change.(noted)
	if !ok {
		return
	}
	for _, line := range n.Notes() {
		h.Say(p.masked(line))
	}
}

// endApplied ends a run that applied, or tried to. A file the plan removed is
// recorded as removed, not written; a preset no plugin writes ends it not
// ready, and otherwise a Closer's words follow the count.
func endApplied(h Host, p Plan, out coreapi.Outcome) int {
	if out.Word == model.Done && !out.Nothing {
		h.MarkApplied()
		removed := map[string]bool{}
		for _, t := range out.Plan.Files {
			if t.Delete {
				removed[t.Path] = true
			}
		}
		var wrote []string
		var added []string
		gone := 0
		for _, at := range out.Changes {
			if removed[at] {
				wrote = append(wrote, "removed "+p.maskedPath(at))
				gone++
				continue
			}
			wrote = append(wrote, "wrote "+p.maskedPath(at))
			added = append(added, at)
		}
		h.AddChanges(wrote)
		if p.Applying {
			sayNotes(h, p)
		}
		// a removal is counted apart from the writes: "3 files written, 2
		// removed", never "5 files written"
		n := len(out.Changes) - gone
		what := fmt.Sprintf("%d %s written", n, fileWord(n))
		if gone > 0 {
			what += fmt.Sprintf(", %d removed", gone)
		}
		return h.End(sayingAdd(p, appliedEnding(p, what+", run "+out.Run), added))
	}
	return endOutcome(h, p, out)
}

// adder is a change that says the command that adds the placed files it wrote.
type adder interface {
	AddPlaced(here model.Root, wrote []string, mask func(string) string) ([]string, bool)
}

// sayingAdd is e with the command that adds the files placed among wrote to
// git, where there are any: check holds a placed file only once git tracks it.
// It is the line to run next, unless e has one already. Where no line can carry
// the folders, words say it.
func sayingAdd(p Plan, e Ending, wrote []string) Ending {
	a, ok := p.Change.(adder)
	if !ok {
		return e
	}
	folders, hidden := a.AddPlaced(p.Here, wrote, p.Mask)
	if len(folders) == 0 && !hidden {
		return e
	}
	add, err := "", model.ErrInWords
	if !hidden && p.Line != nil {
		add, err = p.Line(append([]string{"git", "add", "--"}, folders...))
	}
	switch {
	case err != nil:
		e.What += "; add the files placed in each .gragas/presets folder to git"
	case e.Next == "":
		e.Next = add
	default:
		e.What += "; add the placed files to git: " + add
	}
	return e
}

// appliedEnding is how a run that applied ends, what being the files it
// wrote and its run: not ready when the change binds a tool no installed
// plugin writes a preset for, and otherwise done, with a Closer's words after
// the count.
func appliedEnding(p Plan, what string) Ending {
	if u, ok := p.Change.(presetsUnwritten); ok {
		if tools := slices.Clone(u.PresetsUnwritten()); len(tools) > 0 {
			for i, tool := range tools {
				tools[i] = p.masked(tool)
			}
			// the record is written and the preset is not: not ready, as
			// preset --check ends on it
			return Ending{Word: model.NotReady, What: what + "; no installed plugin writes a preset for " + strings.Join(tools, ", "), Next: "gragas plugin add <folder>"}
		}
	}
	e := Ending{Word: model.Done, What: what}
	if cl, ok := p.Change.(Closer); ok {
		if said, next := cl.Closing(); said != "" {
			e.What, e.Next = e.What+"; "+said, next
		}
	}
	return e
}

// namer is a Changer that names something though it has nothing to write.
type namer interface{ Unchanged() string }

// endOutcome ends a run on an outcome that wrote nothing it kept: nothing to do,
// a refusal, or a failure, which names the run and says what was put back. A
// failure over a release gragas refuses ends refused, and names the run and
// what was put back too.
func endOutcome(h Host, p Plan, out coreapi.Outcome) int {
	switch {
	case out.Word == model.Done:
		sayNotes(h, p)
		what := "nothing to do"
		if n, ok := p.Change.(namer); ok && n.Unchanged() != "" {
			what += "; " + p.masked(n.Unchanged())
		}
		return h.End(Ending{Word: model.Done, What: what})
	case out.Refusal != nil:
		return h.End(Ending{Word: out.Refusal.Word(), What: out.Refusal.Observed(), Steps: out.Refusal.Steps(), Prose: out.Refusal.Advice()})
	}
	word, ended := model.Failed, "failed"
	next, advice, refused := coreapi.OverARefusedRelease(out)
	if refused {
		word, ended = model.Refused, "was refused"
	}
	what := "the run " + ended
	if out.Failure != nil {
		what = fmt.Sprintf("run %s %s (%s)", out.Failure.Run(), ended, out.Failure.Kind())
		if out.RolledBack {
			what += ", and every file was put back as it was"
		}
	}
	if out.Cause != nil {
		h.Fault(out.Cause)
	}
	// a screen draws the steps in place of next, and a step is a line to type
	steps := model.StepsOf(out.Cause)
	return h.End(Ending{Word: word, What: what, Next: next, Steps: steps, Prose: advice && len(steps) == 0})
}

// fileWord is "file" or "files" for n.
func fileWord(n int) string {
	if n == 1 {
		return "file"
	}
	return "files"
}
