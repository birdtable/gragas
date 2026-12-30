package project_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestSinceListsTheRulesThatStandOtherwise: a reviewer who is not shown a
// dropped or loosened rule lets the branch in.
func TestSinceListsTheRulesThatStandOtherwise(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, s model.Strength) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Strength: s}
	}
	no := func(model.RuleID) bool { return false }
	none := func(model.RuleID) []model.RuleDifference { return nil }
	was := project.Standings([]model.Rule{rule("a.x.1", model.Must), rule("a.x.2", model.Should), rule("a.x.3", model.Must), rule("a.x.4", model.Must)}, []string{"a"}, nil, no, none)
	now := project.Standings([]model.Rule{rule("a.x.1", model.Must), rule("a.x.2", model.Must), rule("a.x.4", model.Must), rule("a.x.5", model.Must)}, []string{"a"}, nil,
		func(id model.RuleID) bool { return id == "a.x.4" }, none)
	var said []string
	for _, r := range project.Since([]model.ListedRule{}, now, was) {
		line := string(r.Rule) + " " + string(r.State)
		if r.Was != nil {
			line += " was " + r.Was.Taken + " " + string(r.Was.Strength)
		}
		said = append(said, line)
	}
	want := []string{"a.x.2  was yes should", "a.x.3 gone was yes must", "a.x.4  was yes must", "a.x.5 "}
	if !slices.Equal(said, want) {
		t.Errorf("since lists %q, want %q", said, want)
	}
}

// TestSinceDoesNotListARuleWhoseLinesOnlyChangedPlace. Risk: a pin whose
// skip lines or folders were put in another order lists its rules as changed.
func TestSinceDoesNotListARuleWhoseLinesOnlyChangedPlace(t *testing.T) {
	t.Parallel()
	stands := func(folders ...string) map[model.RuleID]model.RuleStanding {
		var lines []model.RuleDifference
		for _, f := range folders {
			lines = append(lines, model.RuleDifference{Kind: model.DiffLeftOut, Path: f})
		}
		return map[model.RuleID]model.RuleStanding{"a.x.1": {Taken: model.TakenYes, Differences: lines}}
	}
	if got := project.Since([]model.ListedRule{}, stands("b", "a"), stands("a", "b")); len(got) != 0 {
		t.Errorf("lines in another order list %v", got)
	}
	if got := project.Since([]model.ListedRule{}, stands("a", "a"), stands("a", "b")); len(got) != 1 {
		t.Errorf("another folder lists %v, want the rule", got)
	}
}

// TestSinceWithAToolNotAskedSaysTheStatesThePinKnows. Risk: a rule the pin
// leaves out or does not take read as one nobody could judge.
func TestSinceWithAToolNotAskedSaysTheStatesThePinKnows(t *testing.T) {
	t.Parallel()
	stands := func(taken string) model.RuleStanding {
		return model.RuleStanding{Taken: taken, Strength: model.Must, Status: model.Active}
	}
	now := map[model.RuleID]model.RuleStanding{"a.x.1": stands(model.TakenLeftOut), "a.x.2": stands(model.TakenNot), "a.x.3": stands(model.TakenYes)}
	got := map[model.RuleID]model.RuleState{}
	for _, r := range project.Since(nil, now, map[model.RuleID]model.RuleStanding{}) {
		got[r.Rule] = r.State
	}
	want := map[model.RuleID]model.RuleState{"a.x.1": model.StateLeftOut, "a.x.2": model.StateNotTaken, "a.x.3": model.StateUnknown}
	if !maps.Equal(got, want) {
		t.Errorf("states %v, want %v", got, want)
	}
}

// TestARuleTheTakeDropsStandsOtherwise: what --since compares says a rule that
// no line of take names as not taken.
// Risk: a take is shortened and the list since a ref shows nothing.
func TestARuleTheTakeDropsStandsOtherwise(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "a.x.1", Status: model.Active}, {ID: "a.x.2", Status: model.Active}}
	got := project.Standings(rules, []string{"a"}, []model.Take{{Rule: "a.x.1"}},
		func(model.RuleID) bool { return false }, func(model.RuleID) []model.RuleDifference { return nil })
	if got["a.x.1"].Taken != model.TakenYes || got["a.x.2"].Taken != model.TakenNot {
		t.Errorf("standings = %+v, want a.x.1 taken and a.x.2 not", got)
	}
}
