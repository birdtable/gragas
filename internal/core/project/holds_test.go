package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleGetsOneWordByItsBestBindingThatHolds: held, half, reader or open.
// Risk: a rule is counted as held that nothing runs.
func TestARuleGetsOneWordByItsBestBindingThatHolds(t *testing.T) {
	t.Parallel()
	const off = "the entry is off"
	whole := model.Binding{Key: "whole", Severity: model.SeverityError, Rung: 1}
	part := model.Binding{Key: "part", Severity: model.SeverityError, Rung: 1, Misses: "a case"}
	gone := model.Binding{Key: "gone", Severity: model.SeverityError, Rung: 1}
	warns := model.Binding{Key: "warns", Severity: model.SeverityWarning, Rung: 1}
	read := model.Binding{Rung: model.MaxRung}
	boundOff := model.Binding{Key: "bound-off", Severity: model.SeverityOff, Rung: 1}
	cases := []struct {
		name     string
		strength model.Strength
		bindings []model.Binding
		word     project.Hold
		why      string
	}{
		{"a whole check", model.Must, []model.Binding{whole}, project.HoldHeld, ""},
		{"a whole check beside one that is off", model.Must, []model.Binding{gone, whole}, project.HoldHeld, ""},
		{"a whole check and a reader", model.Must, []model.Binding{read, whole}, project.HoldHeld, ""},
		{"a check that misses", model.Must, []model.Binding{part}, project.HoldHalf, ""},
		{"a check that misses, the whole one off", model.Must, []model.Binding{gone, part}, project.HoldHalf, ""},
		{"a reader alone", model.Must, []model.Binding{read}, project.HoldReader, ""},
		{"a check that is off, and a reader", model.Must, []model.Binding{gone, read}, project.HoldOpen, off},
		{"a must that only warns", model.Must, []model.Binding{warns}, project.HoldOpen, "its checks only warn"},
		{"a should that only warns", model.Should, []model.Binding{warns}, project.HoldHeld, ""},
		{"no binding", model.Must, nil, project.HoldOpen, "the rulebook has no check for it"},
		{"bound off alone", model.Must, []model.Binding{boundOff}, project.HoldOpen, "the rulebook has no check for it"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := model.Rule{ID: "x.a.1", Status: model.Active, Strength: c.strength, Bindings: c.bindings}
			word, why := project.HoldOf(r, func(b model.Binding) string {
				if b.Key == "gone" {
					return off
				}
				return ""
			})
			if word != c.word || why != c.why {
				t.Errorf("the rule is %q with the reason %q, want %q with %q", word, why, c.word, c.why)
			}
		})
	}
}

// TestTheFourCountsAddUpToTheRulesThatApply: and one entry switched off moves
// one rule to open.
func TestTheFourCountsAddUpToTheRulesThatApply(t *testing.T) {
	t.Parallel()
	rule := func(id string, status model.Status, bs ...model.Binding) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: status, Strength: model.Must, Bindings: bs}
	}
	check := model.Binding{Key: "k", Severity: model.SeverityError, Rung: 1}
	misses := model.Binding{Key: "m", Severity: model.SeverityError, Rung: 1, Misses: "a case"}
	rules := []model.Rule{
		rule("x.a.1", model.Active, check), rule("x.a.2", model.Trial, misses),
		rule("x.a.3", model.Active, model.Binding{Rung: model.MaxRung}), rule("x.a.4", model.Active, check),
		rule("x.a.5", model.Proposed, check), rule("y.a.1", model.Active, check),
	}
	for _, off := range []model.RuleID{"", "x.a.4"} {
		got := project.SumHolds(rules, func(r model.Rule) bool { return project.Applies(r, project.Scope{Parts: []string{"x"}}) }, func(id model.RuleID, _ model.Binding) string {
			if id == off {
				return "off"
			}
			return ""
		})
		held, open := 2, 0
		if off != "" {
			held, open = 1, 1
		}
		if got.Held != held || got.Half != 1 || got.Reader != 1 || len(got.Open) != open {
			t.Errorf("with %q off the counts are %+v, want %d held, 1 half, 1 reader and %d open", off, got, held, open)
		}
		if sum := got.Held + got.Half + got.Reader + len(got.Open); sum != 4 {
			t.Errorf("the four add up to %d, want the 4 rules that apply", sum)
		}
	}
}
