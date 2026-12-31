package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestASwitchNamesAsLostTheSecondOfTwoRulesThatBecomeOne: where two rules
// become one, a skip of the first leaves out the new rule, though the second
// was in force, and the plan names the second as a check that is lost. Both
// are written as pairs. Risk: a check switched off by a yes that named no
// loss.
func TestASwitchNamesAsLostTheSecondOfTwoRulesThatBecomeOne(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Maps = []model.BundleRuleMap{{Toward: "globex", Rows: []model.RuleMapRow{
		switchRow("a.1", "g.1", model.MapSame), switchRow("a.2", "g.1", model.MapSame),
		switchRow("a.3", "g.3", model.MapSame), switchRow("a.3", "g.2", model.MapSame)}}}
	in.Skips = []model.Skip{{Rule: "a.1"}}
	delta, sections := project.PlanSwitch(in)
	want := []string{
		"lost: a.2, as g.1 is left out by the skip of a.1",
		"lost: a.4, which no rule of globex 2.0.0 takes",
		// the first arrival takes the decisions of a.3, the other has none
		"gained: g.2",
		"gained: g.9",
	}
	if got := sectionOf(t, sections, project.SwitchChecks); !slices.Equal(got, want) {
		t.Errorf("the checks are\n%q\nwant\n%q", got, want)
	}
	pairs := model.Change{Entity: "pin", Field: "same", After: "a.1=g.1, a.2=g.1, a.3=g.3"}
	if !slices.Contains(delta.Changes, pairs) {
		t.Errorf("the delta %+v lacks %+v", delta.Changes, pairs)
	}
}

// TestASwitchNamesARuleThatGetsALowerLevel: a rule that stays in force and
// gets a lower level is named beside the lost ones. Risk: a check that only
// reports, taken for the one that failed the run.
func TestASwitchNamesARuleThatGetsALowerLevel(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Maps = []model.BundleRuleMap{acmeMap()}
	in.Levels = []model.PinLevel{{For: "rule:g.2", Is: model.LoudWarn}}
	_, sections := project.PlanSwitch(in)
	want := "quieter: a.2 was at the release's own level, and g.2 is at warn"
	if got := sectionOf(t, sections, project.SwitchChecks); !slices.Contains(got, want) {
		t.Errorf("the checks %q lack %q", got, want)
	}
}

// TestASwitchWritesAnewOnlyANameTheTargetGivesAnotherRule: a pair whose old
// number the target gives to another rule keeps no row of same, and its lines
// and findings are written under the new id. --same goes before the map's row,
// and the plan shows both rules. Risk: a row that the next command refuses, or
// a skip that leaves out the other rule of its number.
func TestASwitchWritesAnewOnlyANameTheTargetGivesAnotherRule(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Rules[0].Statement, in.To.Rules[2].Statement = "Wrap every error.", "Name the failed call."
	in.To.Rules = append(in.To.Rules, model.Rule{ID: "a.1", Statement: "Another demand."})
	in.From.Maps = []model.BundleRuleMap{acmeMap()}
	in.Same = []model.PinPair{{Old: "a.1", New: "g.3"}}
	in.Skips = []model.Skip{{Rule: "a.1", In: []string{"cmd"}}}
	in.Baselines = []model.BaselineRow{{Rule: "a.1", Tool: "golangci-lint", Count: 4}}
	if err := project.CheckSame(in); err != nil {
		t.Fatal(err)
	}
	moves := project.SwitchRecords(in)
	if len(moves.Skips) != 1 || moves.Skips[0].To != "g.3" || len(moves.Baselines) != 1 || moves.Baselines[0].Rule != "g.3" {
		t.Errorf("the skips are %+v and the baselines %+v, want both under g.3", moves.Skips, moves.Baselines)
	}
	if want := []model.PinPair{{Old: "a.2", New: "g.2"}, {Old: "a.3", New: "g.3"}}; !slices.Equal(moves.Pairs, want) {
		t.Errorf("the pairs are %+v, want %+v and none of a.1", moves.Pairs, want)
	}
	_, sections := project.PlanSwitch(in)
	lines := sectionOf(t, sections, project.SwitchRules)
	for _, want := range []string{
		`paired: a.1 is g.3, as --same says: a.1 says "Wrap every error"; g.3 says "Name the failed call"`,
		"also kept: a.1 is g.1; the project's skips, lines of change and baselines of a.1 go to g.3 alone",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("the rules %q lack %q", lines, want)
		}
	}
}

// TestASwitchRefusesAPairOfSameThatNamesNoRule: --same names a rule left and a
// rule in force of the target, each old one once. Risk: a typed id that moves
// nothing and is read as done.
func TestASwitchRefusesAPairOfSameThatNamesNoRule(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		same []model.PinPair
		says string
	}{
		"no rule left":    {[]model.PinPair{{Old: "x.1", New: "g.1"}}, "acme 1.2.0 holds no rule x.1 in force"},
		"no rule arrived": {[]model.PinPair{{Old: "a.1", New: "g.7"}}, "globex 2.0.0 holds no rule g.7 in force"},
		"a rule twice":    {[]model.PinPair{{Old: "a.1", New: "g.1"}, {Old: "a.1", New: "g.2"}}, "--same names a.1 twice"},
		"its own id":      {[]model.PinPair{{Old: "a.1", New: "a.1"}}, "with its own id"},
		"an old id left":  {[]model.PinPair{{Old: "w.1", New: "a.1"}}, "with its own id"},
		"an old id to":    {[]model.PinPair{{Old: "a.1", New: "w.2"}}, "with its own id"},
		"a proposed rule": {[]model.PinPair{{Old: "a.2", New: "g.8"}}, "globex 2.0.0 holds no rule g.8 in force"},
	} {
		in := switchInput()
		in.To.Rules = append(in.To.Rules, model.Rule{ID: "a.1", Status: model.Active, Aliases: []model.RuleID{"w.2"}},
			model.Rule{ID: "g.8", Status: model.Proposed})
		in.From.Rules[0].Aliases = []model.RuleID{"w.1"}
		in.Same = tc.same
		if err := project.CheckSame(in); err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v, want a refusal saying %q", name, err, tc.says)
		}
	}
}

// TestASwitchListsEveryDecisionThatFindsNoNewRule: each place of the project
// that names a rule no rule of the target takes is listed by name, and one a
// pair takes is not. Risk: an exemption or a comment that holds for nothing
// after the yes, unsaid.
func TestASwitchListsEveryDecisionThatFindsNoNewRule(t *testing.T) {
	t.Parallel()
	in := switchInput()
	in.From.Maps = []model.BundleRuleMap{acmeMap()}
	in.Named = []project.Named{
		{Where: "the take on line 3 of pin.json", Name: "a.4"},
		{Where: "a row of exemptions.json", Name: "a.4"},
		{Where: "the comment on line 9 of a.go", Name: "a.4"},
		{Where: "the comment on line 9 of a.go", Name: "a.1"},
		{Where: "the comment on line 9 of a.go", Name: "the"},
	}
	_, sections := project.PlanSwitch(in)
	want := []string{
		"the take on line 3 of pin.json names a.4, and no rule of globex 2.0.0 takes it",
		"a row of exemptions.json names a.4, and no rule of globex 2.0.0 takes it",
		"the comment on line 9 of a.go names a.4, and no rule of globex 2.0.0 takes it",
	}
	if got := sectionOf(t, sections, project.SwitchNoRule); !slices.Equal(got, want) {
		t.Errorf("the decisions are\n%q\nwant\n%q", got, want)
	}
}
