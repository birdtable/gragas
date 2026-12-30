package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheListSaysEachRuleOnceWithItsState: a rule listed as checked that
// nothing runs, or one missing from the list, hides what the project lacks.
func TestTheListSaysEachRuleOnceWithItsState(t *testing.T) {
	t.Parallel()
	linter := model.Binding{Key: "k", Severity: model.SeverityError, Rung: 1}
	run := model.Binding{Key: "run", Severity: model.SeverityError, Rung: 1}
	gone := model.Binding{Key: "gone", Severity: model.SeverityError, Rung: 1}
	placed := model.Binding{Key: "placed", Severity: model.SeverityError, Rung: 1}
	reader := model.Binding{Rung: model.MaxRung}
	rule := func(id model.RuleID, b ...model.Binding) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Strength: model.Must, Bindings: b}
	}
	rules := []model.Rule{
		rule("a.x.1", linter),
		rule("a.x.2", run),
		rule("a.x.3", reader),
		rule("a.x.4"),
		rule("a.x.5", gone),
		rule("a.x.6", linter),
		rule("b.x.1", linter),
		rule("a.x.7", linter),
		rule("a.y.1", placed),
		rule("a.y.2", linter, placed),
		{ID: "a.x.8", Status: model.Retired},
	}
	got := project.ListRules(rules, project.Listing{
		Applies: func(r model.Rule) bool { return r.ID != "b.x.1" && r.ID != "a.x.7" },
		NotHeld: func(_ model.RuleID, b model.Binding) string {
			if b.Key == "gone" {
				return "the entry is off"
			}
			return ""
		},
		Recorded: func(b model.Binding) bool { return b.Key == "run" },
		Waits: func(_ model.RuleID, b model.Binding) []string {
			if b.Key == "placed" {
				return []string{"layers"}
			}
			return nil
		},
		LeftOut: func(id model.RuleID) bool { return id == "a.x.6" },
		Parts:   []string{"a"},
	})
	var said []string
	for _, r := range got {
		if r.Partial {
			r.Why += " partly"
		}
		said = append(said, string(r.Rule)+" "+string(r.State)+" "+r.Why)
	}
	want := []string{
		"a.x.1 checked ", "a.x.2 recorded ", "a.x.3 text only a reader judges it", "a.x.4 text only the rulebook has no check for it",
		"a.x.5 not checked the entry is off", "a.x.6 left out ", "b.x.1 not taken ", "a.y.1 waiting layers", "a.y.2 checked  partly",
	}
	if !slices.Equal(said, want) {
		t.Errorf("the list is %q, want %q", said, want)
	}
}
