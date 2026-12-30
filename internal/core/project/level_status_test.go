package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestStatusCountsTheRulesAtALevel: an active rule in force that a line of
// level names is counted once; one the project leaves out, a retired one and
// one only an ended line names are not.
func TestStatusCountsTheRulesAtALevel(t *testing.T) {
	t.Parallel()
	rule := func(id string) model.Rule { return model.Rule{ID: model.RuleID(id), Status: model.Active} }
	retired := rule("go.a.4")
	retired.Status = model.Retired
	book := model.Book{Rules: []model.Rule{rule("go.a.1"), rule("go.a.2"), rule("go.a.3"), retired}}
	skips := []model.Skip{{Rule: "go.a.2", Reason: "r"}}
	for name, c := range map[string]struct {
		levels []model.PinLevel
		want   int
	}{
		"all, twice": {[]model.PinLevel{{For: "all", Is: model.LoudWarn}, {For: "rule:go.a.1", Is: model.LoudError}}, 2},
		"ended":      {[]model.PinLevel{{For: "all", Is: model.LoudWarn, Until: "2026-01-01"}}, 0},
		"none":       {nil, 0},
	} {
		pin := model.Pin{Tags: []string{"part:go"}, Skips: skips, Levels: c.levels}
		got := project.Status(project.StatusInput{Book: book, Loaded: project.Loaded{Pin: pin}, Day: "2027-01-01"})
		if got.RulesAtLevel != c.want {
			t.Errorf("%s: %d rules at a level, want %d", name, got.RulesAtLevel, c.want)
		}
	}
}
