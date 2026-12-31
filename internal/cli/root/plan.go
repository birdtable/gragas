package root

// The root's side of the plan seam (S43, A9; architecture 5, step 6b of):
// the form itself is internal/cli/run, which holds no cobra. Here the root
// says whether a command takes --apply and was given it, and is the Host the
// form draws through.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// applyFlag is the one yes (A42): the flag that applies a plan, and the
// answer to the form's question when nobody is there to give it.
const applyFlag = run.ApplyFlag

// A planForm is the one question a plan command asks at a terminal, with the
// flag that answers it in a script (cli.environment.14). Build it with
// newForm.
type planForm = run.Form

// newForm is the form of c that asks question and is answered by flag. A
// flag c does not take is refused: a form never names an answer its command
// lacks.
func newForm(c *cobra.Command, question, flag string) (planForm, error) {
	name, _ := strings.CutPrefix(flag, "--")
	form, err := run.NewForm(c.Flags().Lookup(name) != nil, c.CommandPath(), question, flag)
	if err != nil {
		return form, fmt.Errorf("build form: %w", err)
	}
	return form, nil
}

// changer is what the form runs: core/api's Change.
type changer = run.Changer

// A planRun is one plan command's run of the form.
type planRun struct {
	// look shows the plan and applies nothing: the plan command.
	look bool
	// cmd is the command that asks; it takes --apply.
	cmd    *cobra.Command
	change changer
	// next is the command line with --apply, the line a declined run ends on.
	next string
	// upgrade is how upgrade is typed where the folder needs the subject said.
	upgrade string
	// argv is the words next is made of, before any quoting.
	argv []string
	// ask is whether a person can answer: s.canAsk(), so not under --json,
	// in CI or off a terminal.
	ask bool
	// name, what and confirmed are a step's that is hard to take back: the
	// thing it is about, what that is, and what --confirm gave; hard is why
	// the name is asked for, "" for one that cannot be taken back (run.Plan).
	name, what, confirmed, hard string
}

// plan runs pr's change through the form of internal/cli/run and returns the
// exit code. A names list that cannot be read ends the run not ready before
// the plan is made, given --apply too: no plan could be drawn under it. So does a
// line said before the plan that was withheld: nothing is written after it.
func (s *session) plan(ctx context.Context, pr planRun) int {
	mask, unread := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if unread != nil {
		return s.end(ending{word: model.NotReady, what: unread.Error()})
	}
	if s.cutBy != nil {
		return s.end(ending{word: model.NotReady, what: notWhole + s.cutBy.Error()})
	}
	hidden, why := s.hides(pr.argv, pr.next)
	if why != "" {
		return s.end(ending{word: model.NotReady, what: why})
	}
	applying, err := pr.cmd.Flags().GetBool(strings.TrimPrefix(applyFlag, "--"))
	fresh := freshGiven(pr.cmd)
	if fresh {
		pr.next = ""
	}
	here, unopened := s.p.World.Tree.Open("")
	if unopened != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + unopened.Error(), steps: model.StepsOf(unopened)})
	}
	if pr.look {
		var rulebook string
		if f := pr.cmd.Flags().Lookup("rulebook"); f != nil {
			rulebook = f.Value.String()
		}
		return run.Look(ctx, planHost{s}, run.Plan{Here: here, Line: s.line, Path: pr.cmd.CommandPath(), Change: pr.change, Held: hidden, Mask: mask, Upgrade: pr.upgrade, Rulebook: rulebook},
			func(made model.Plan) { s.data = coreapi.PlanDocument(made, mask) })
	}
	code := run.Run(ctx, planHost{s}, run.Plan{
		Here: here, Line: s.line,
		Path: pr.cmd.CommandPath(), Takes: pr.cmd.Flags().Lookup(strings.TrimPrefix(applyFlag, "--")) != nil,
		Applying: err == nil && applying, OnlyAsked: fresh, Change: pr.change, Next: pr.next, Held: hidden, Ask: pr.ask,
		Name: pr.name, What: pr.what, Confirmed: pr.confirmed, Hard: pr.hard, Mask: mask,
	})
	// the answer holds no section of a plan
	if named, ok := pr.change.(interface{ Weaker() []string }); ok {
		s.weaker = named.Weaker()
	}
	if asked, ok := pr.change.(interface{ OpenRows() []string }); ok {
		s.open = asked.OpenRows()
	}
	if named, ok := pr.change.(interface{ Drafts() []string }); ok {
		s.drafts = named.Drafts()
	}
	if named, ok := pr.change.(interface{ Dropped() []string }); ok {
		s.dropped = named.Dropped()
	}
	return code
}

// planHost is the session as the form's Host.
type planHost struct{ s *session }

func (h planHost) Say(line string)        { h.s.say(line) }
func (h planHost) Diag(label, msg string) { h.s.diag(label, msg) }
func (h planHost) Die(msg string) int     { return h.s.dieSaying("", msg) }
func (h planHost) End(e run.Ending, lead ...model.Block) int {
	if lines := h.s.belowLines(); len(lines) > 0 {
		at := len(lead)
		if at > 0 {
			if _, footer := lead[at-1].(model.DryRunFooter); footer {
				at--
			}
		}
		lead = slices.Insert(slices.Clone(lead), at, model.Block(model.Note{}), model.Block(model.Copied{Lines: lines}))
	}
	return h.s.end(ending{word: e.Word, what: e.What, next: e.Next, steps: e.Steps, prose: e.Prose}, lead...)
}
func (h planHost) Ask(ctx context.Context, prompt string) (string, error) {
	return h.s.p.World.Terminal.Ask(ctx, prompt)
}
func (h planHost) SetChanges(lines []string) { h.s.changes = lines }
func (h planHost) AddChanges(lines []string) { h.s.changes = append(h.s.changes, lines...) }
func (h planHost) MarkApplied()              { h.s.applied = true }

// Fault says why a run failed, each line with its logins and the listed names
// hidden. Under a list that cannot be read it says that alone, as an ending does.
func (h planHost) Fault(err error) {
	mask, unread := coreapi.MaskEnding(h.s.p.World.Owned, h.s.p.Config.NamesFile)
	if unread != nil {
		h.s.diag("error: ", unread.Error())
		return
	}
	lines := errorLines(err)
	for i, line := range lines {
		lines[i] = mask(line)
	}
	h.s.diag("error: ", lines...)
}
