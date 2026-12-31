package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: the agent files' pairs read from the release for every rule.
func TestNoPairIsReadForARuleWhoseTextsAreHeld(t *testing.T) {
	t.Parallel()
	read := shownPairs([]model.Rule{{ID: "a.b.1", Held: true}, {ID: "a.b.2"}},
		func(model.RuleID, int) (*model.RulePair, error) { return &model.RulePair{Number: 1}, nil })
	for id, want := range map[model.RuleID]bool{"a.b.1": false, "a.b.2": true} {
		if got, err := read(id, 1); err != nil || (got != nil) != want {
			t.Errorf("%s: pair %+v, %v, want one %v", id, got, err, want)
		}
	}
}
