package store

import (
	"testing"

	"github.com/birdtable/gragas/internal/scaletest"
)

// TestTheStandingViewSaysWhatTheDeriveDoes holds rule_standing to link.Derive
// on a rule for each way a binding counts. Risk: the release reads another
// standing from the view than the other commands print.
func TestTheStandingViewSaysWhatTheDeriveDoes(t *testing.T) {
	t.Parallel()
	rules, grid, chain := scaletest.StandingRules()
	view, derived, err := scaletest.Standings(t.Context(), New(scaletest.TableFiles(), nil), rules, grid, chain)
	if err != nil {
		t.Fatal(err)
	}
	if len(view) != len(rules) || len(derived) != len(rules) {
		t.Fatalf("%d rules: the view has %d, the derive %d", len(rules), len(view), len(derived))
	}
	want := map[string]bool{}
	for _, line := range derived {
		want[line] = true
	}
	wrong := 0
	for _, line := range view {
		if !want[line] {
			wrong++
			if wrong <= 5 {
				t.Errorf("the view says %q, the derive does not", line)
			}
		}
	}
	if wrong > 0 {
		t.Errorf("%d rules of %d differ", wrong, len(rules))
	}
}
