package root

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The rule command's three words plan their change over the store's files
// (internal/core/api/rule_store.go) and write it only with --apply. The words
// live in internal/cli/cmd/rule.
//
// The questions of rule new are asked at a terminal one by one. Each names the
// flag that answers it in a script (cli.environment.14), and the same list is
// the check that a flag is missing off a terminal, so a question and its flag
// cannot drift apart.

// RuleNew asks for what the request leaves out, then plans the draft rule.
func (k kitSession) RuleNew(ctx context.Context, cmd kit.Cmd, req model.NewStoredRule) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the rule command was run with %T, not a cobra command", cmd)
	}
	strength, concern := string(req.Strength), req.Part
	if req.Concern != "" {
		concern += "." + req.Concern
	}
	qs := []prompted{
		{flag: "--concern", ask: "Which concern, as part.concern?", to: &concern},
		{flag: "--statement", ask: "What is the rule, in one sentence?", to: &req.Statement},
		{flag: "--strength", ask: "How firmly does it bind (must, should or may)?", to: &strength},
	}
	if code, ok := s.asked(ctx, c, qs); !ok {
		return code
	}
	req.Part, req.Concern, _ = strings.Cut(concern, ".")
	req.Strength = model.Strength(strength)
	return s.ruleStore(ctx, c, false, planned(ctx, s, coreapi.PlanRuleNew, req))
}

// RuleEdit plans the change of a rule's statement or strength.
func (k kitSession) RuleEdit(ctx context.Context, cmd kit.Cmd, req model.EditStoredRule) int {
	return k.s.ruleWord(ctx, cmd, planned(ctx, k.s, coreapi.PlanRuleEdit, req))
}

// RulePromote plans the step of a rule up its life.
func (k kitSession) RulePromote(ctx context.Context, cmd kit.Cmd, req model.PromoteStoredRule) int {
	return k.s.ruleWord(ctx, cmd, planned(ctx, k.s, coreapi.PlanRulePromote, req))
}

// RuleDemote asks for the reason when it is left out, then plans the rule back
// to proposed.
func (k kitSession) RuleDemote(ctx context.Context, cmd kit.Cmd, req model.DemoteStoredRule) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the rule command was run with %T, not a cobra command", cmd)
	}
	qs := []prompted{{flag: "--reason", ask: "Why does it go back to proposed, on one line?", to: &req.Reason}}
	if code, ok := s.asked(ctx, c, qs); !ok {
		return code
	}
	return s.ruleStore(ctx, c, false, planned(ctx, s, coreapi.PlanRuleDemote, req))
}

// RuleRetire plans the retirement of a rule.
func (k kitSession) RuleRetire(ctx context.Context, cmd kit.Cmd, req model.RetireStoredRule) int {
	return k.s.ruleWord(ctx, cmd, planned(ctx, k.s, coreapi.PlanRuleRetire, req))
}

// planned is the plan of one rule word over the session's ports, as ruleStore asks for it.
func planned[R any](ctx context.Context, s *session, plan func(context.Context, port.Ports, model.ChangeAsk, string, coreapi.Liner, R) (*model.RuleStorePlan, error), req R) rulePlanner {
	return func(w port.Ports, ask model.ChangeAsk, who string) (*model.RuleStorePlan, error) {
		return plan(ctx, w, ask, who, recordLine, req)
	}
}

// A rulePlanner makes the plan of one rule word from the session's ports, with
// the history of this run, what the session asks it with and the person who
// makes the change.
type rulePlanner func(w port.Ports, ask model.ChangeAsk, who string) (*model.RuleStorePlan, error)

// ruleWord is ruleStore for the command a rule word was run as.
func (s *session) ruleWord(ctx context.Context, cmd kit.Cmd, mk rulePlanner) int {
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the rule command was run with %T, not a cobra command", cmd)
	}
	return s.ruleStore(ctx, c, false, mk)
}

// ruleStore plans with mk, shows the plan and writes it only when --apply was
// given: --apply is the only way a rule command writes. Where nameless is true
// it goes on with who "" in a repository where git is set to no name or no
// address.
func (s *session) ruleStore(ctx context.Context, c *cobra.Command, nameless bool, mk rulePlanner) int {
	argv, _ := ruleArgv(c, c.Flags().Args())
	if code, ok := s.noAddressTyped(c, argv); !ok {
		return code
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	run := s.rec.id()
	if run == "" {
		run = "dry-run"
	}
	h, err := s.p.History(run)
	switch {
	case errors.Is(err, ErrNoGit):
		return s.noGit()
	case err != nil:
		return s.end(ending{word: model.Failed, what: "git could not be set up: " + err.Error(), steps: model.StepsOf(err)})
	}
	who, err := gitName(ctx, h, root, nameless)
	if r, ok := coreapi.AsRefusal(err); ok {
		// git says what it lacks, and each line that sets it
		return s.end(ending{word: r.Word(), what: r.Observed(), steps: r.Steps(), prose: r.Advice()})
	}
	if err != nil {
		// git itself failed: no setting of a name is the fix
		return s.end(ending{word: model.Failed, what: "git could not say who makes the change: " + err.Error(), steps: model.StepsOf(err)})
	}
	w := s.p.World
	w.History = h // promote counts the release tags
	plan, err := mk(w, model.ChangeAsk{Root: root, NamesFile: s.p.Config.NamesFile}, who)
	err = coreapi.MaskRefusal(s.p.World.Owned, s.p.Config.NamesFile, err)
	if r, ok := planRefusal(err); ok {
		return s.end(s.apart(ending{word: r.Word(), what: r.Observed(), steps: r.Steps(), prose: r.Advice()}))
	}
	var refused *model.RuleRefused // its hint is always advice
	switch {
	case errors.Is(err, coreapi.ErrRuleUnsaid): // and so no history entry can hold the words
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	case errors.As(err, &refused) && refused.NotReady:
		return s.end(ending{word: model.NotReady, what: refused.Msg, next: refused.Hint, prose: true})
	case errors.As(err, &refused):
		next, unread := s.refusedNext(refused)
		if unread != "" {
			return s.end(ending{word: model.NotReady, what: unread})
		}
		return s.end(ending{word: model.Refused, what: refused.Msg, next: next, prose: true})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: coreapi.NextOf(err, "gragas validate")})
	case err != nil:
		return s.end(ending{word: model.Failed, what: "the plan could not be made: " + err.Error(), steps: model.StepsOf(err)})
	}
	if plan.Notice != "" {
		s.warn("%s", plan.Notice)
	}
	for _, line := range plan.Notes {
		s.say(line)
	}
	for _, line := range plan.Shown {
		s.say(line)
	}
	if !applyGiven(c) {
		return s.unapplied(plan)
	}
	if err := coreapi.MaskRefusal(s.p.World.Owned, s.p.Config.NamesFile, coreapi.ApplyRuleStore(ctx, s.p.World, root, plan)); err != nil {
		if errors.As(err, &refused) {
			return s.end(ending{word: model.Refused, what: refused.Msg, next: refused.Hint, prose: true})
		}
		return s.end(ending{word: model.Failed, what: "the plan could not be written: " + err.Error(), steps: model.StepsOf(err)})
	}
	s.applied = true
	return s.end(ending{word: model.Done, what: plan.Summary})
}

// unapplied ends a rule command given no --apply with the line that writes plan.
func (s *session) unapplied(plan *model.RuleStorePlan) int {
	argv := withApply(plan.Argv, len(plan.Argv))
	next := s.again(argv)
	hidden, unread := s.hides(argv, next)
	if unread != "" {
		return s.end(ending{word: model.NotReady, what: unread})
	}
	if hidden {
		next = "type the same command again by hand with --apply: it holds a name on the names list"
	}
	return s.end(ending{word: model.Declined, what: plan.Summary + ": nothing was written", next: next})
}

// refusedNext is what a refused rule command says to do: the refusal's hint,
// and after it the line of the command the refusal gives, written as a plan's
// line is. unread says why the names list could not be read.
func (s *session) refusedNext(refused *model.RuleRefused) (next, unread string) {
	argv := refused.Argv
	if argv == nil {
		return refused.Hint, ""
	}
	line := s.again(argv)
	hidden, unread := s.hides(argv, line)
	if hidden {
		line = "type the same command again by hand with " + strings.Join(argv[len(argv)-2:], " ") + ": it holds a name on the names list"
	}
	return refused.Hint + line, unread
}

// planRefusal is err as the refusal it holds, an adapter's or the one a release's
// checkers are refused with. Its words are as they were made, not yet masked.
func planRefusal(err error) (*model.Refusal, bool) {
	if r, ok := coreapi.AsRefusal(err); ok {
		return r, true
	}
	r, ok, unmade := coreapi.RefusalOf(err)
	return r, ok && unmade == nil
}

// gitName is the name and address git is set to at root, as "name <email>". Where
// nameless is true and git can name nobody it is "" and no error.
func gitName(ctx context.Context, h port.History, root model.Root, nameless bool) (string, error) {
	id, err := h.Who(ctx, root)
	if r, ok := coreapi.AsRefusal(err); ok && nameless && r.Word() == model.NotReady {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return id.Name + " <" + id.Email + ">", nil
}

// A prompted is one answer a command needs: the flag that gives it, the words
// asked at a terminal, and where the answer goes.
type prompted struct {
	flag, ask string
	to        *string
	// skip is true when the answer is not needed given the others.
	skip func() bool
}

// asked runs the questions of c in order. A flag given on the command line is
// its answer. A missing one is asked at a terminal, and the answer is set as
// its flag, so the line of the yes names it and guard staged can make the plan
// again from the line alone; off a terminal it ends the run as a usage
// error naming the flag. ok is false when the run has ended.
func (s *session) asked(ctx context.Context, c *cobra.Command, qs []prompted) (code int, ok bool) {
	for _, q := range qs {
		name := strings.TrimPrefix(q.flag, "--")
		if (q.skip != nil && q.skip()) || c.Flags().Changed(name) {
			continue
		}
		if !s.canAsk() {
			return s.end(ending{word: model.Usage, what: fmt.Sprintf("%s is needed: %s", q.flag, q.ask), next: helpLine(c)}), false
		}
		if c.Flags().Lookup(name) == nil {
			return s.die("the question %q names %s, which %s does not take", q.ask, q.flag, c.CommandPath()), false
		}
		answer, err := s.p.World.Terminal.Ask(ctx, q.prompt())
		if err != nil && !errors.Is(err, io.EOF) {
			return s.end(ending{word: model.Failed, what: "the answer could not be read: " + err.Error(), steps: model.StepsOf(err)}), false
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return s.end(ending{word: model.Declined, what: "no answer to: " + q.ask, next: helpLine(c)}), false
		}
		if err := c.Flags().Set(name, answer); err != nil {
			return s.end(ending{word: model.Usage, what: fmt.Sprintf("%s cannot be %q: %v", q.flag, coreapi.ShownWord(answer), err), next: helpLine(c)}), false
		}
		*q.to = answer
	}
	return 0, true
}

// prompt is the question as asked at a terminal, naming the flag that answers it
// in a script (cli.environment.14).
func (q prompted) prompt() string { return q.ask + " (" + q.flag + " answers it in a script)" }
