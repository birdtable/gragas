package store

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/scaletest"
)

// TestTheStandingViewSaysWhatItsFileHolds holds rule_standing on a rule for
// each way a binding counts. testdata/rule_standing.golden is a line a rule by
// rule id: the standing, then whether it is on trial, blocked and unproven. It
// is changed by a person who reads it and never by this test. Risk: the view,
// which alone decides a standing, changes its mind unseen.
func TestTheStandingViewSaysWhatItsFileHolds(t *testing.T) {
	t.Parallel()
	rules, grid, chain := scaletest.StandingRules()
	view, err := scaletest.Standings(t.Context(), New(scaletest.TableFiles(), nil), rules, grid, chain)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/rule_standing.golden")
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Collect(strings.Lines(string(data)))
	if len(want) != len(rules) || len(view) != len(rules) {
		t.Fatalf("%d rules: the view has %d, the file %d", len(rules), len(view), len(want))
	}
	wrong := 0
	for i, line := range view {
		if line != want[i] {
			wrong++
			if wrong <= 5 {
				t.Errorf("the view says %q, the file %q", line, want[i])
			}
		}
	}
	if wrong > 0 {
		t.Errorf("%d rules of %d differ", wrong, len(rules))
	}
}
