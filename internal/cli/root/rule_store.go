package root

import (
	"context"
	"errors"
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
	return s.ruleStore(ctx, c, planned(ctx, s, coreapi.PlanRuleNew, req))
}

// RuleEdit plans the change of a rule's statement or strength.
func (k kitSession) RuleEdit(ctx context.Context, cmd kit.Cmd, req model.EditStoredRule) int {
	return k.s.ruleWord(ctx, cmd, planned(ctx, k.s, coreapi.PlanRuleEdit, req))
}

// RuleRetire plans the retirement of a rule.
func (k kitSession) RuleRetire(ctx context.Context, cmd kit.Cmd, req model.RetireStoredRule) int {
	return k.s.ruleWord(ctx, cmd, planned(ctx, k.s, coreapi.PlanRuleRetire, req))
}

// planned is the plan of one rule word over the session's ports, as ruleStore asks for it.
func planned[R any](ctx context.Context, s *session, plan func(context.Context, port.Ports, coreapi.RuleAsk, R) (*model.RuleStorePlan, error), req R) rulePlanner {
	return func(ask coreapi.RuleAsk) (*model.RuleStorePlan, error) { return plan(ctx, s.p.World, ask, req) }
}

// A rulePlanner makes the plan of one rule word from what the session asks it with.
type rulePlanner func(coreapi.RuleAsk) (*model.RuleStorePlan, error)

// ruleWord is ruleStore for the command a rule word was run as.
func (s *session) ruleWord(ctx context.Context, cmd kit.Cmd, mk rulePlanner) int {
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the rule command was run with %T, not a cobra command", cmd)
	}
	return s.ruleStore(ctx, c, mk)
}

// ruleStore plans with mk, shows the plan and writes it only when --apply was
// given: --apply is the only way a rule command writes.
func (s *session) ruleStore(ctx context.Context, c *cobra.Command, mk rulePlanner) int {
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
	id, err := h.Who(ctx, root)
	if r, ok := coreapi.AsRefusal(err); ok {
		// git says what it lacks, and each line that sets it
		return s.end(ending{word: r.Word(), what: r.Observed(), steps: r.Steps()})
	}
	if err != nil {
		return s.end(ending{word: model.NotReady, what: "git names no one to make the change as: " + err.Error(), next: "git config user.name"})
	}
	plan, err := mk(coreapi.RuleAsk{Root: root, Who: id.Name + " <" + id.Email + ">", At: s.p.World.Clock.Now(), Record: recordLine, NamesFile: s.p.Config.NamesFile})
	var refused *model.RuleRefused
	var unsaid *coreapi.RuleUnsaid // no line, and so no history entry, can hold the command's words
	switch {
	case errors.As(err, &unsaid):
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	case errors.As(err, &refused):
		return s.end(ending{word: model.Refused, what: refused.Msg, next: refused.Hint})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: coreapi.NextOf(err, "gragas validate")})
	case err != nil:
		return s.end(ending{word: model.Failed, what: "the plan could not be made: " + err.Error(), steps: model.StepsOf(err)})
	}
	if plan.Notice != "" {
		s.warn("%s", plan.Notice)
	}
	for _, line := range plan.Shown {
		s.say(line)
	}
	if !applyGiven(c) {
		return s.end(ending{word: model.Declined, what: plan.Summary + ": nothing was written", next: s.again(withApply(plan.Argv, len(plan.Argv)))})
	}
	if err := coreapi.ApplyRuleStore(ctx, s.p.World, root, plan); err != nil {
		if errors.As(err, &refused) {
			return s.end(ending{word: model.Refused, what: refused.Msg, next: refused.Hint})
		}
		return s.end(ending{word: model.Failed, what: "the plan could not be written: " + err.Error(), steps: model.StepsOf(err)})
	}
	s.applied = true
	return s.end(ending{word: model.Done, what: plan.Summary})
}
