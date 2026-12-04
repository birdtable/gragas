package coreapi

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RulePromote is the change that moves a rule of the rulebook in ask.Root one
// step up its life. The release count and the preset diff are the request's:
// the count is zero until releases are counted and the diff is empty until
// bindings exist.
func RulePromote(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.PromoteRule) (*Change, *model.Refusal, error) {
	return compose(ctx, p, ask, req.ID, withFiles(&req, &req.Files, lifecycle.PlanPromote))
}

// RuleConfirm is the change that moves the review-by of an active rule on and
// records who confirmed it.
func RuleConfirm(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.ConfirmRule) (*Change, *model.Refusal, error) {
	return compose(ctx, p, ask, req.ID, withFiles(&req, &req.Files, lifecycle.PlanConfirm))
}

// decisionRuleFiles are the rules files that hold a rule standing on a
// decision, one to a line: the files a decision plan may change. The second
// value says where each such rule lives, "<id> <file>" to a line.
func decisionRuleFiles(l format.Loaded) (files, sites string) {
	var list, at []string
	for _, r := range l.Book.Rules {
		if r.Reasoning == nil || r.Reasoning.Decision == "" {
			continue
		}
		if f, err := format.RuleFile(l, string(r.ID)); err == nil {
			at = append(at, string(r.ID)+" "+f)
			if !slices.Contains(list, f) {
				list = append(list, f)
			}
		}
	}
	return strings.Join(list, "\n"), strings.Join(at, "\n")
}
