package model_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestBoundRulesAreTheLiveRulesWithABinding: a rule counts when it is active or
// trial and the coverage names a binding of it, whatever its Held flag says; a
// retired or proposed rule with a binding, and a live rule with none, do not.
func TestBoundRulesAreTheLiveRulesWithABinding(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "a.b.1", Status: model.Active},
		{ID: "a.b.2", Status: model.Trial},
		{ID: "a.b.3", Status: model.Retired},
		{ID: "a.b.4", Status: model.Proposed},
		{ID: "a.b.5", Status: model.Active},
		{ID: "a.b.6", Status: model.Active},
	}
	c := model.Coverage{Rules: []model.CoverRule{
		{Rule: "a.b.1", Held: false, Entries: []string{"t k"}},
		{Rule: "a.b.2", Held: true, Entries: []string{"t j"}},
		{Rule: "a.b.3", Held: true, Entries: []string{"t i"}},
		{Rule: "a.b.4", Entries: []string{"t h"}},
		{Rule: "a.b.5", Held: true, Entries: []string{}},
	}}
	var got []model.RuleID
	for _, r := range c.BoundRules(rules) {
		got = append(got, r.ID)
	}
	if want := []model.RuleID{"a.b.1", "a.b.2"}; !slices.Equal(got, want) {
		t.Errorf("BoundRules = %v, want %v", got, want)
	}
}
