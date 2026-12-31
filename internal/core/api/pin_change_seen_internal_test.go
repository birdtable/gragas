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
	got, err := changeChecks(l, model.Book{Rules: rules}, "2026-12-31", claimsSaid{mask: asIs}, model.ProjectCheck{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"change of go.a.1: changed lint a to 2 in . because why",
		"change of go.c.1: does nothing, as no rule that has the setting is in force",
		"change of go.d.1: redundant, as the rule is retired",
	}
	if strings.Join(got.Exempt, "\n") != strings.Join(want, "\n") {
		t.Errorf("check says %q, want %q", got.Exempt, want)
	}
}

// TestOfTwoChangedSettingsOnOneLineOnlyTheMustRulesIsSaid: a pin written on
// one line changes two settings of a should rule, and a must rule holds one of
// them: check says that one, and nothing of the other.
// Planted failure: a line is found by its line in the file and its rule, so the
// other setting is said as a must rule's too.
func TestOfTwoChangedSettingsOnOneLineOnlyTheMustRulesIsSaid(t *testing.T) {
	t.Parallel()
	of := func(key string) model.Binding {
		return model.Binding{Tool: "lint", Key: key, Value: 1.0, Severity: model.SeverityError}
	}
	rules := []model.Rule{
		{ID: "go.a.1", Strength: model.Should, Status: model.Active, Bindings: []model.Binding{of("a"), of("b")}},
		{ID: "go.b.1", Strength: model.Must, Status: model.Active, Bindings: []model.Binding{of("b")}},
	}
	var l project.Loaded
	l.Pin.Changes = []model.PinChange{
		{Rule: "go.a.1", Tool: "lint", Key: "a", Value: int64(2), Reason: "why", Line: 1},
		{Rule: "go.a.1", Tool: "lint", Key: "b", Value: int64(3), Reason: "why", Line: 1},
	}
	got, err := changeChecks(l, model.Book{Rules: rules}, "2026-12-31", claimsSaid{mask: asIs}, model.ProjectCheck{})
	if err != nil {
		t.Fatal(err)
	}
	want := "change of go.a.1: changed lint b to 3 in . because why"
	if said := strings.Join(got.Exempt, "\n"); said != want {
		t.Errorf("check says %q, want %q", said, want)
	}
}

// TestAWasIsTheReleasesValueOrAnOpenQuestion: a was that is the release's
// value says nothing, one the lock keeps a question for is listed as open, any
// other is a finding, and so is a line for no rule of the release.
// Planted failure: a was written by hand passes in silence.
func TestAWasIsTheReleasesValueOrAnOpenQuestion(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.a.1", Strength: model.Should, Status: model.Active,
		Bindings: []model.Binding{{Tool: "lint", Key: "a", Value: 5.0, Severity: model.SeverityError}}}}
	for name, c := range map[string]struct {
		rule          string
		was           any
		asked         []model.LockAsked
		exempt, found string
	}{
		"the release's value":  {rule: "go.a.1", was: int64(5)},
		"an open question":     {rule: "go.a.1", was: int64(3), asked: []model.LockAsked{{Tool: "lint", Key: "a", Was: "3"}}, exempt: "the question is open: the rulebook's value was 3 and is 5, and the project's 9 holds"},
		"written by hand":      {rule: "go.a.1", was: int64(4), asked: []model.LockAsked{{Tool: "lint", Key: "a", Was: "3"}}, found: "has was 4, and the rulebook's value is 5"},
		"no rule of that name": {rule: "go.z.1", found: "the release holds no rule with that id"},
	} {
		var l project.Loaded
		l.PinPath = ".gragas/pin.json"
		l.Records.Lock = &model.LockRecord{Asked: c.asked}
		l.Pin.Changes = []model.PinChange{{Rule: c.rule, Value: int64(9), Was: c.was, Reason: "why", Line: 1}}
		got, err := wasChecks(l, rules, asIs, model.ProjectCheck{})
		if err != nil {
			t.Fatal(err)
		}
		exempt := strings.Join(got.Exempt, "\n")
		if (c.exempt == "") != (exempt == "") || !strings.Contains(exempt, c.exempt) {
			t.Errorf("%s: listed %q, want %q", name, exempt, c.exempt)
		}
		var found []string
		for _, f := range got.Findings {
			found = append(found, f.Msg)
		}
		if said := strings.Join(found, "\n"); (c.found == "") != (said == "") || !strings.Contains(said, c.found) {
			t.Errorf("%s: found %q, want %q", name, said, c.found)
		}
	}
}
