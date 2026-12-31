package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckListsEachLineOfLevel: a line a person wrote is listed with its
// reason and fails nothing, and one past its day is said to hold no more.
// Planted failures: a level is taken up unsaid, an ended line reads as one that
// holds, or a mistyped rule is read past.
func TestCheckListsEachLineOfLevel(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.errors.1"}}
	l := project.Loaded{PinPath: ".gragas/pin.json", Pin: model.Pin{Levels: []model.PinLevel{
		{For: "all", Is: model.LoudReport, Line: 2},
		{For: "rule:go.errors.1", Is: model.LoudError, In: []string{"a", "b"}, Until: "2027-02-01", Reason: "soon", Line: 3},
		{For: "all", Is: model.LoudWarn, In: []string{"c"}, Until: "2026-01-01", Line: 4},
		{For: "rule:go.none.1", Is: model.LoudWarn, Line: 5},
	}}}
	for name, row := range map[string]struct {
		day  string
		want []string
	}{
		"a day is known": {"2027-01-01", []string{
			"level of all: at report in the whole project for as long as the line stands: " + project.NoReason,
			`level of rule:go.errors.1: at error in 2 places until 2027-02-01: the pin's reason is "soon"`,
			"level of all: ended on 2026-01-01, so it holds no more",
		}},
		"no day is known": {"", []string{
			"level of all: at report in the whole project for as long as the line stands: " + project.NoReason,
			"level of rule:go.errors.1: its last day is not judged, as no day is known, so it holds nothing",
			"level of all: its last day is not judged, as no day is known, so it holds nothing",
		}},
	} {
		day, want := row.day, row.want
		got := levelChecks(l, rules, day, model.ProjectCheck{})
		if !slices.Equal(got.Exempt, want) {
			t.Errorf("%s: check lists %q, want %q", name, got.Exempt, want)
		}
		if len(got.Findings) != 1 || got.Findings[0].Line != 5 {
			t.Errorf("%s: the findings are %+v, want one, at line 5", name, got.Findings)
		}
	}
}
