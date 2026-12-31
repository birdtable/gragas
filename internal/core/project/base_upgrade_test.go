package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAMoveNamesANeedlessLevelLine: a level line the new release has itself is
// named as needless, and one it has not stays.
// Risk: a person never learns the line says nothing.
func TestAMoveNamesANeedlessLevelLine(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.errors.3", Statement: "Return early.", Status: model.Active}
	lines := project.BaseLines{Levels: []model.PinLevel{{For: "rule:go.errors.3", Is: model.LoudError, Line: 1}}}
	for name, c := range map[string]struct {
		is   model.Loudness
		want string
	}{
		"the line's own level": {model.LoudError, "level rule:go.errors.3 (line 1): needless, since the new base has this level itself: a person can take it out"},
		"no level":             {"", "level rule:go.errors.3 (line 1): stays"},
	} {
		next := rule
		next.Level = c.is
		got := project.PlanBaseMove("rulebook.json", lines, []model.Rule{rule}, []model.Rule{next}, "0.10.0", func(s string) string { return s })
		if !slices.Contains(got.Own, c.want) || len(got.Open) != 0 {
			t.Errorf("%s: %q, open %q; want %q", name, got.Own, got.Open, c.want)
		}
	}
}

// TestAMoveNamesALineOnARetiredRule: a skip, level or change line on a rule
// the new release retires is said to have nothing left to act on, with what
// replaced the rule where something did, and does not keep the move back.
// Risk: a skip is said to stay while the rule that took over comes in unskipped.
func TestAMoveNamesALineOnARetiredRule(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.size.1", Status: model.Active, Bindings: []model.Binding{{Tool: "lint", Key: "lines", Value: 80, Severity: "error", Rung: 1}}}
	for name, r := range map[string]struct {
		by  model.RuleID
		end string
	}{
		"nothing took over": {"", "its rule is retired in 0.10.0: a person can take it out"},
		"another took over": {"go.size.2", "its rule is retired in 0.10.0, replaced by go.size.2: a person can take it out"},
	} {
		retired := rule
		retired.Status, retired.ReplacedBy = model.Retired, r.by
		for of, c := range map[string]struct {
			lines project.BaseLines
			said  string
		}{
			"skip":   {project.BaseLines{Skips: []model.Skip{{Rule: "go.size.1", Reason: "r", Line: 2}}}, "skip go.size.1 (line 2): "},
			"level":  {project.BaseLines{Levels: []model.PinLevel{{For: "rule:go.size.1", Is: model.LoudError, Line: 3}}}, "level rule:go.size.1 (line 3): "},
			"change": {project.BaseLines{Changes: []model.PinChange{{Rule: "go.size.1", Value: int64(120), Reason: "r", Line: 4}}}, "change go.size.1 (line 4): "},
		} {
			got := project.PlanBaseMove("rulebook.json", c.lines, []model.Rule{rule}, []model.Rule{retired}, "0.10.0", func(s string) string { return s })
			if !slices.Equal(got.Own, []string{c.said + r.end}) || len(got.Open) != 0 {
				t.Errorf("%s, %s: %q, open %q; want %q", of, name, got.Own, got.Open, c.said+r.end)
			}
		}
	}
}

// TestAMoveNamesALevelAndAScopeThatChanged: a rule the new release has at
// another level, or holding elsewhere, gets a line.
// Risk: a base loosens a rule and the yes is given without a word of it.
func TestAMoveNamesALevelAndAScopeThatChanged(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.errors.3", Status: model.Active, Level: model.LoudError, Scope: &model.RuleScope{Paths: []string{"a/**"}}}
	for name, c := range map[string]struct {
		change func(*model.Rule)
		want   string
	}{
		"quieter":         {func(r *model.Rule) { r.Level = model.LoudReport }, "rule go.errors.3: its level error to report"},
		"one more exempt": {func(r *model.Rule) { r.Exemptions = []model.Exemption{{Paths: []string{"gen/**"}, Reason: "r"}} }, "rule go.errors.3: where it holds changed"},
		"other paths":     {func(r *model.Rule) { r.Scope = &model.RuleScope{Paths: []string{"b/**"}} }, "rule go.errors.3: where it holds changed"},
	} {
		next := rule
		c.change(&next)
		got := project.PlanBaseMove("rulebook.json", project.BaseLines{}, []model.Rule{rule}, []model.Rule{next}, "0.10.0", func(s string) string { return s })
		if !slices.Equal(got.Rules, []string{c.want}) {
			t.Errorf("%s: %q; want %q", name, got.Rules, c.want)
		}
	}
}

// TestAMoveKeepsStayOfALineWithARuleStillActive: a line that names a retired
// rule and a live one has something left to act on.
// Risk: a person takes out a line that still leaves a rule out.
func TestAMoveKeepsStayOfALineWithARuleStillActive(t *testing.T) {
	t.Parallel()
	tags := []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + ".size"}}
	base := []model.Rule{{ID: "go.size.1", Status: model.Retired, Tags: tags}, {ID: "go.size.2", Status: model.Active, Tags: tags}}
	lines := project.BaseLines{Skips: []model.Skip{{Subject: "size", Reason: "r", Line: 2}}}
	got := project.PlanBaseMove("rulebook.json", lines, base, base, "0.10.0", func(s string) string { return s })
	if want := []string{"skip size (line 2): stays"}; !slices.Equal(got.Own, want) {
		t.Errorf("%q; want %q", got.Own, want)
	}
}
