package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAPairHandsAnOldRulesDecisionToTheNewOne: a rule given back to the base.
// The project's own rule is gone, the pin pairs its number with the base's, and
// the skip of the old number leaves out the base's rule, listed as such. With no
// pair the line is orphaned, and a pair that names a rule the release lacks
// stops the check.
// Planted failure: check reads the release without the pairs.
func TestAPairHandsAnOldRulesDecisionToTheNewOne(t *testing.T) {
	t.Parallel()
	book := goRules(rule("go.errors.1", "active", "task", "gate"))
	for _, paired := range []bool{true, false} {
		w, l := projectOf(t, book, map[string]string{"Taskfile.yml": taskfileWith}, "go")
		l.Pin.Skips = []model.Skip{{Rule: "acme.errors.1", Reason: "not here"}}
		if paired {
			l.Pin.Same = []model.PinPair{{Old: "acme.errors.1", New: "go.errors.1"}}
		}
		got, err := checkIn(t, w, l, asked())
		if err != nil {
			t.Fatal(err)
		}
		orphaned := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.Kind == model.GateOrphanedWaiver })
		listed := slices.ContainsFunc(got.Exempt, func(s string) bool { return strings.HasPrefix(s, "skip of go.errors.1: ") })
		if orphaned == paired || listed != paired {
			t.Errorf("paired %v: findings %+v, exempt %q", paired, got.Findings, got.Exempt)
		}
	}
	w, l := projectOf(t, book, map[string]string{"Taskfile.yml": taskfileWith}, "go")
	l.Pin.Same = []model.PinPair{{Old: "acme.errors.1", New: "go.errors.9"}}
	if _, err := checkIn(t, w, l, asked()); err == nil || !strings.Contains(err.Error(), "go.errors.9 as new") {
		t.Errorf("a pair of no rule: %v", err)
	}
}
