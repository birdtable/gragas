package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWholeRowUnderARulesOldIDClearsTheRule: a row for the whole project
// stands for the rule under the id it has now.
func TestAWholeRowUnderARulesOldIDClearsTheRule(t *testing.T) {
	t.Parallel()
	current := project.CurrentIDs([]model.Rule{{ID: "go.errors.2", Aliases: []model.RuleID{"go.errors.1"}}})
	got := renamedClears(map[model.RuleID]string{"go.errors.1": "a row"}, current)
	if got["go.errors.2"] != "a row" {
		t.Errorf("clears = %v, want go.errors.2 cleared", got)
	}
}
