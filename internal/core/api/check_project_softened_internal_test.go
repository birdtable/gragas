package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheSoftenedKindsAreTheOnesASoftRuleIsListedUnder: of a finding of each
// kind under a should rule, mustOnly marks those of model.SoftenedKinds, but
// for the three of a recorded run, which soften marks
// (TestOnlyAMustRulesRecordedFindingEndsTheCheck).
//
// Risk: the help names a kind as softened for a should rule and it is not, or
// the reverse.
func TestTheSoftenedKindsAreTheOnesASoftRuleIsListedUnder(t *testing.T) {
	t.Parallel()
	recorded := []model.GateKind{model.GateRecordedRunRefused, model.GateRecordedRunFault, model.GateRecordedAskWeakened}
	var found []model.GateFinding
	for _, k := range model.ProjectKinds() {
		found = append(found, model.GateFinding{Kind: k, Rule: "go.errors.1"})
	}
	mustOnly(model.Book{Rules: []model.Rule{{ID: "go.errors.1", Strength: model.Should, Status: model.Active}}}, found)
	for _, f := range found {
		if want := slices.Contains(model.SoftenedKinds(), f.Kind) && !slices.Contains(recorded, f.Kind); f.Advisory != want {
			t.Errorf("%s of a should rule: advisory %t, want %t", f.Kind, f.Advisory, want)
		}
	}
	for _, k := range recorded {
		if !slices.Contains(model.SoftenedKinds(), k) {
			t.Errorf("%s is not among the softened kinds", k)
		}
	}
}
