package coreapi

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheListsWaitingBindingsAreThoseStatusSaysWait. Risk: status says a rule
// waits for a place and the list calls it checked.
func TestTheListsWaitingBindingsAreThoseStatusSaysWait(t *testing.T) {
	t.Parallel()
	bound := func(place string) []model.Binding {
		return []model.Binding{{Tool: "standin", Key: "k", Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": place}}}
	}
	book := model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths"}, {ID: "layers", Shape: "paths"}}},
		Rules:      []model.Rule{{ID: "go.a.1", Bindings: bound("views")}, {ID: "go.b.1", Bindings: bound("layers")}},
	}
	pinned := map[string]any{"views": []any{"web/**"}}
	said := placesOfRules(book, pinned, map[model.RuleID]bool{"go.a.1": true, "go.b.1": true})
	var listed []string
	for b, places := range maps.All(waitingPlaces(book, pinned)) {
		listed = append(listed, b.rule+" waits for "+strings.Join(places, ", "))
	}
	slices.Sort(listed)
	if want := []string{"go.b.1 waits for layers"}; !slices.Equal(said, want) || !slices.Equal(listed, want) {
		t.Errorf("status says %q and the list takes %q, want %q of both", said, listed, want)
	}
}

// TestTheListCallsNoRuleOfAToolOutsideItsPluginsVersionsChecked: the installed
// tool is at a version its plugin doesn't serve, and its config file has the
// rule's entry all the same. A rule of another tool is checked.
//
// Risk: check says the tool may judge in another way, and check --list calls
// the rule checked.
func TestTheListCallsNoRuleOfAToolOutsideItsPluginsVersionsChecked(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, tool string) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Strength: model.Must, Bindings: []model.Binding{{Tool: tool, Key: "k", Rung: 1}}}
	}
	l := project.Loaded{Pin: model.Pin{Tags: []string{"part:go"}}}
	got, err := listedRules(l, holdsFrom{
		book:    model.Book{Rules: []model.Rule{rule("go.a.1", "lint"), rule("go.b.1", "other")}},
		units:   []unit{{dir: ".", scope: project.Scope{Parts: []string{"go"}}}},
		judged:  []audit.Judged{{Rule: "go.a.1", Tool: "lint", Key: "k"}, {Rule: "go.b.1", Tool: "other", Key: "k"}},
		outside: []string{"lint"}, mask: func(s string) string { return s },
	})
	if err != nil {
		t.Fatal(err)
	}
	states := map[model.RuleID]model.RuleState{}
	for _, r := range got {
		states[r.Rule] = r.State
	}
	if want := map[model.RuleID]model.RuleState{"go.a.1": model.StateNotChecked, "go.b.1": model.StateChecked}; !maps.Equal(states, want) {
		t.Errorf("the list says %v, want %v", states, want)
	}
}
