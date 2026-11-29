package coreapi

// rule retire, restore, replace and demote: the four plans that end a rule's
// life, return it or take it back to proposed. Each is one composition of
// rule.go's steps; the rules of what may be done are the lifecycle context's.

import (
	"context"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RuleRetire is the change that retires a rule of the rulebook in ask.Root.
func RuleRetire(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.RetireRule) (*Change, *model.Refusal, error) {
	return compose(ctx, p, ask, req.ID, withFiles(&req, &req.Files, lifecycle.PlanRuleRetire))
}

// RuleRestore is the change that returns a retired rule as active.
func RuleRestore(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.RestoreRule) (*Change, *model.Refusal, error) {
	return compose(ctx, p, ask, req.ID, withFiles(&req, &req.Files, lifecycle.PlanRuleRestore))
}

// RuleReplace is the change that adds a successor and retires the old rule.
func RuleReplace(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.ReplaceRule) (*Change, *model.Refusal, error) {
	return compose(ctx, p, ask, req.ID, withFiles(&req, &req.Files, lifecycle.PlanRuleReplace))
}

// RuleDemote is the change that takes an active or trial rule back to
// proposed, its id kept; the reason is in the line the change records.
func RuleDemote(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.DemoteRule) (*Change, *model.Refusal, error) {
	return compose(ctx, p, ask, req.ID, withFiles(&req, &req.Files, lifecycle.PlanDemote))
}
