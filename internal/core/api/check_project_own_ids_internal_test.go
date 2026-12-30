package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestMustRulesOfTheLayoutKeyAreThoseWithASet: a file set is held for a rule,
// which the project's own file may name with no layout binding, so the sets say
// which must rules the layout check judges.
// Planted failure: the layout key's own bindings say it.
func TestMustRulesOfTheLayoutKeyAreThoseWithASet(t *testing.T) {
	t.Parallel()
	of := func(id string, strength model.Strength, key string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: strength, Bindings: []model.Binding{{Tool: audit.Program, Key: key}}}
	}
	b := model.Book{Rules: []model.Rule{of("go.a.1", model.Must, audit.KeyLayout), of("go.a.2", model.Must, audit.KeyNames),
		of("go.a.3", model.Should, audit.KeyLayout), of("go.a.4", model.Must, audit.KeyLayout), of("ts.a.1", model.Must, audit.KeyLayout)}}
	sets := []model.FolderSet{{Rule: "go.a.2"}, {Rule: "go.a.3"}, {Rule: "go.a.4"}, {Rule: "ts.a.1"}}
	cleared := func(rule string) (string, bool) { return "", rule == "go.a.4" }
	got := mustRules(b, []string{"go"}, sets, cleared)
	if want := []model.RuleID{"go.a.2"}; !slices.Equal(got[audit.KeyLayout], want) || !slices.Equal(got[audit.KeyNames], want) {
		t.Errorf("the must rules are %v, want %v under the layout and the names key", got, want)
	}
}
