package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
)

// replacesNothing is a line for each rule of a rulebook that says it replaces
// another: only a project's own folder switches a rule off.
func replacesNothing(rules []model.Rule) []model.Notice {
	var out []model.Notice
	for _, r := range rules {
		if r.Replaces == nil {
			continue
		}
		out = append(out, model.Notice{Entity: string(r.ID), Msg: fmt.Sprintf("replaces %s, which has no effect in a rulebook", r.Replaces.Rule)})
	}
	return out
}

// fillDraft gives a rule with no binding the strength, status and origin its
// line leaves out, as the load does: a written value is never replaced.
func (r *ruleLine) fillDraft() {
	if len(r.Bindings) > 0 {
		return
	}
	if r.Strength == "" {
		r.Strength = model.Should
	}
	if r.Status == "" {
		r.Status = model.Proposed
	}
	if r.Origin == "" {
		r.Origin = model.Authored
	}
}
