package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func pickerStructure() model.Structure {
	return model.Structure{Layers: []model.Layer{
		{Slug: "base", Name: "Base", Parts: []model.Part{{Slug: "std", Name: "Standard"}}},
		{Slug: "stack", Name: "Stack", Parts: []model.Part{{Slug: "go"}, {Slug: "database"}, {Slug: "web"}}},
	}}
}

// TestTheBaseLayerIsAlwaysOnAndTheFilesTickTheRest: the base layer's parts are
// on and cannot be taken off, and a part is ticked when its slug is a kind the
// files show.
// Planted failure: a base part not ticked, or a part ticked with no file for it.
func TestTheBaseLayerIsAlwaysOnAndTheFilesTickTheRest(t *testing.T) {
	t.Parallel()
	got := project.Choices(pickerStructure(), []string{"go"})
	if want := []string{"std", "go"}; !slices.Equal(project.Ticked(got), want) {
		t.Fatalf("ticked = %v, want %v", project.Ticked(got), want)
	}
	if !got[0].Parts[0].Always || got[1].Parts[0].Always {
		t.Errorf("always = %v and %v, want the base part alone", got[0].Parts[0].Always, got[1].Parts[0].Always)
	}
}

// TestAnAnswerTicksTheNumbersAndKeepsTheBase: the numbers run from 1 down the
// layers, an answer that leaves the base part out keeps it, an empty answer
// keeps what was ticked, and a number outside the list is named.
// Planted failure: Pick taking the base layer off, or counting from 0.
func TestAnAnswerTicksTheNumbersAndKeepsTheBase(t *testing.T) {
	t.Parallel()
	cs := project.Choices(pickerStructure(), []string{"go"})
	picked, bad := project.Pick(cs, []int{3})
	if bad != 0 || !slices.Equal(project.Ticked(picked), []string{"std", "database"}) {
		t.Errorf("picked 3 = %v (bad %d), want std and database", project.Ticked(picked), bad)
	}
	if kept, _ := project.Pick(cs, nil); !slices.Equal(project.Ticked(kept), []string{"std", "go"}) {
		t.Errorf("an empty answer gave %v, want what was ticked", project.Ticked(kept))
	}
	for _, n := range []int{0, 5, -1} {
		if _, bad := project.Pick(cs, []int{2, n}); bad != n {
			t.Errorf("a list holding %d named %d as outside", n, bad)
		}
	}
}

// TestTheCountsSplitWhatAToolHoldsFromWhatReviewHolds: only active rules of a
// followed part count, a binding that is off or at the review rung holds
// nothing, and a rule scoped to a kind the project does not declare is out.
// Planted failure: a retired rule counted, or a review binding read as a tool.
func TestTheCountsSplitWhatAToolHoldsFromWhatReviewHolds(t *testing.T) {
	t.Parallel()
	tool := model.Binding{Tool: "t", Severity: model.SeverityError, Rung: 1}
	review := model.Binding{Tool: "r", Severity: model.SeverityWarning, Rung: model.MaxRung}
	off := model.Binding{Tool: "t", Severity: model.SeverityOff, Rung: 1}
	book := model.Book{Rules: []model.Rule{
		{ID: "std.a.1", Status: model.Active, Bindings: []model.Binding{tool}},
		{ID: "std.a.2", Status: model.Active, Bindings: []model.Binding{review}},
		{ID: "std.a.3", Status: model.Active, Bindings: []model.Binding{off}},
		{ID: "std.a.4", Status: model.Active},
		{ID: "std.a.5", Status: model.Retired, Bindings: []model.Binding{tool}},
		{ID: "go.b.1", Status: model.Active, Bindings: []model.Binding{tool}},
		{ID: "web.c.1", Status: model.Active, Bindings: []model.Binding{tool}},
		{ID: "std.a.6", Status: model.Active, Scope: &model.RuleScope{Kinds: []string{"service"}}, Bindings: []model.Binding{tool}},
	}}
	got := project.Count(book, project.Scope{Parts: []string{"std", "go"}, Kinds: []string{"library"}})
	if want := (model.Counts{Apply: 5, Tool: 2, Review: 3}); got != want {
		t.Errorf("counts = %+v, want %+v", got, want)
	}
	if got := project.Count(book, project.Scope{Parts: []string{"std"}, Kinds: []string{"service"}}); got.Apply != 5 {
		t.Errorf("a rule scoped to a declared kind is out: %+v", got)
	}
}

// A rule is in force for a project when it is in force in one of its packages:
// an exemption of one package's kind lifts it from no other.
func TestARuleExemptInOnePackageIsCountedForTheOthers(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.errors.1", Status: model.Active,
		Scope:      &model.RuleScope{Parts: []string{"go"}},
		Exemptions: []model.Exemption{{Kinds: []string{"library"}, Reason: "It has no main package."}}}
	book := model.Book{Rules: []model.Rule{rule}}
	library, tool := project.Scope{Parts: []string{"go"}, Kinds: []string{"library"}}, project.Scope{Parts: []string{"go"}, Kinds: []string{"tool"}}
	for name, c := range map[string]struct {
		scopes []project.Scope
		apply  int
	}{
		"the library alone":  {[]project.Scope{library}, 0},
		"the tool beside it": {[]project.Scope{library, tool}, 1},
	} {
		if got := project.Count(book, c.scopes...).Apply; got != c.apply {
			t.Errorf("%s: %d rules apply, want %d", name, got, c.apply)
		}
	}
}
