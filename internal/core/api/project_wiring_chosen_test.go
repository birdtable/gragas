package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestThePlanSaysTheRulesChoseTheTools: the plan's row names the tools the
// rules chose, and there is none where the tools were named.
//
// Risk: a person approves a plugin without seeing that no word of theirs
// named its tool.
func TestThePlanSaysTheRulesChoseTheTools(t *testing.T) {
	t.Parallel()
	const row = "--tools names no tool, so the rules of the parts and kinds choose them: a, b"
	if said := ToolsFromRules(model.ProjectWiring{FromRules: []string{"a", "b"}}); said != row {
		t.Errorf("row: %q", said)
	}
	if said := ToolsFromRules(model.ProjectWiring{}); said != "" {
		t.Errorf("row with the tools named: %q", said)
	}
}
