package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// source new and decision new are plans over the store's tables, shown and
// written as the rule words are (rule_store.go).

// SourceNew asks for what the request leaves out, then plans the source.
func (k kitSession) SourceNew(ctx context.Context, cmd kit.Cmd, req model.NewSource) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the source command was run with %T, not a cobra command", cmd)
	}
	kind := string(req.Kind)
	qs := []prompted{
		{flag: "--slug", ask: "What slug will a rule cite it by?", to: &req.Slug},
		{flag: "--source-kind", ask: "What kind is it (standard, guide, study, incident, decision-record, vendor-document or own-decision)?", to: &kind},
		{flag: "--title", ask: "What is it called?", to: &req.Title},
		{flag: "--locator", ask: "Where is it: a URL, an ISBN, a DOI, an RFC or a decision's slug?", to: &req.Locator},
	}
	if code, ok := s.asked(ctx, c, qs); !ok {
		return code
	}
	req.Kind = model.SourceKind(kind)
	return s.ruleStore(ctx, c, false, planned(ctx, s, coreapi.PlanSourceNew, req))
}

// DecisionNew asks for what the request leaves out, then plans the decision.
func (k kitSession) DecisionNew(ctx context.Context, cmd kit.Cmd, req model.NewDecisionRecord) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the decision command was run with %T, not a cobra command", cmd)
	}
	var rejected string
	qs := []prompted{
		{flag: "--slug", ask: "What slug will it be named by?", to: &req.Slug},
		{flag: "--title", ask: "What is it called?", to: &req.Title},
		{flag: "--text", ask: "What was decided, and why?", to: &req.Text},
		{flag: "--rejected", ask: "Which option was not taken, and why?", to: &rejected},
	}
	if code, ok := s.asked(ctx, c, qs); !ok {
		return code
	}
	if rejected != "" {
		req.Rejected = []string{rejected}
	}
	return s.ruleStore(ctx, c, false, planned(ctx, s, coreapi.PlanDecisionNew, req))
}

// DecisionGovern asks for what the request leaves out, then plans the change
// of the governance.
func (k kitSession) DecisionGovern(ctx context.Context, cmd kit.Cmd, req model.GovernRulebook) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the decision command was run with %T, not a cobra command", cmd)
	}
	qs := []prompted{
		{flag: "--decision", ask: "Which decision does it stand on?", to: &req.Decision},
		{flag: "--setting", ask: "Which field of the governance?", to: &req.Field},
		{flag: "--new-value", ask: "What is its new value?", to: &req.Value},
	}
	if code, ok := s.asked(ctx, c, qs); !ok {
		return code
	}
	return s.ruleStore(ctx, c, false, planned(ctx, s, coreapi.PlanDecisionGovern, req))
}
