package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleHasOneWording holds the lines of change that word a rule. Planted
// failures: two wordings of one rule, or words for a rule the pin leaves out,
// are taken.
func TestARuleHasOneWording(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.size.1"}, {ID: "go.size.2"}, {ID: "go.size.3", Status: model.Retired}}
	worded := func(rule, sentence string) model.PinChange {
		return model.PinChange{Rule: rule, Sentence: sentence, Reason: "r", Line: 3}
	}
	fault := func(s string) string {
		if s == "bad" {
			return "why"
		}
		return ""
	}
	got, err := project.Worded("pin.json", model.Pin{Changes: []model.PinChange{worded("go.size.1", "Keep it."), {Rule: "go.size.2", Value: 1}, worded("go.size.3", "bad"), worded("no.rule.1", "bad")}}, rules, "2026-01-01", fault)
	if err != nil || len(got) != 1 || got["go.size.1"].Sentence != "Keep it." {
		t.Fatalf("worded %+v, %v", got, err)
	}
	old := []model.Rule{{ID: "go.size.1", Aliases: []model.RuleID{"go.old.1"}}}
	if got, err := project.Worded("pin.json", model.Pin{Changes: []model.PinChange{worded("go.old.1", "Keep it.")}}, old, "2026-01-01", fault); err != nil || got["go.size.1"].Sentence != "Keep it." {
		t.Fatalf("a line under an old id words %+v, %v", got, err)
	}
	for name, c := range map[string]struct {
		lines []model.PinChange
		skips []model.Skip
		says  string
	}{
		"two wordings":       {[]model.PinChange{worded("go.size.1", "Keep it."), worded("go.size.1", "Hold it.")}, nil, "give go.size.1 other words"},
		"a rule left out":    {[]model.PinChange{worded("go.size.1", "Keep it.")}, []model.Skip{{Rule: "go.size.1", Reason: "r"}}, "is left out"},
		"a faulty statement": {[]model.PinChange{worded("go.size.1", "bad")}, nil, "no rule's statement: why"},
	} {
		if _, err := project.Worded("pin.json", model.Pin{Changes: c.lines, Skips: c.skips}, rules, "2026-01-01", fault); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}
