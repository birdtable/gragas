package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestALineThatDoesNothingIsSaid: check says a line of change for a rule that
// is not in force, one for a must rule with its reason, and nothing for one
// that gives a should rule another value.
// Planted failure: the draft rule's line passes in silence, or the must rule's
// is not said.
func TestALineThatDoesNothingIsSaid(t *testing.T) {
	t.Parallel()
	of := func(id model.RuleID, strength model.Strength, status model.Status, key string) model.Rule {
		return model.Rule{ID: id, Strength: strength, Status: status, Bindings: []model.Binding{{Tool: "lint", Key: key, Value: 1.0, Severity: model.SeverityError}}}
	}
	rules := []model.Rule{
		of("go.a.1", model.Must, model.Active, "a"),
		of("go.b.1", model.Should, model.Active, "b"),
		of("go.c.1", model.Must, model.Proposed, "c"),
		of("go.d.1", model.Must, model.Retired, "d"),
	}
	var l project.Loaded
	for i, r := range rules {
		l.Pin.Changes = append(l.Pin.Changes, model.PinChange{Rule: string(r.ID), Value: int64(2), Reason: "why", Line: i + 1})
	}
	got, err := changeChecks(l, rules, "2026-12-31", claimsSaid{mask: asIs}, model.ProjectCheck{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"change of go.a.1: changed lint a to 2 in . because why",
		"change of go.c.1: does nothing, as no rule that has the setting is in force",
		"change of go.d.1: does nothing, as no rule that has the setting is in force",
	}
	if strings.Join(got.Exempt, "\n") != strings.Join(want, "\n") {
		t.Errorf("check says %q, want %q", got.Exempt, want)
	}
}
