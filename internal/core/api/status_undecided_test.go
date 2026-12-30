package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// undecidedBook is a book with an active and a proposed rule that depend on a
// kind: go.errors.4 scoped to cli and daemon and exempt for a library,
// go.errors.5 scoped to cli.
func undecidedBook(b *model.Book) {
	gate := []model.Binding{{Tool: "task", Target: model.TargetConfig, Key: "gate", Severity: model.SeverityError, RunPoint: model.RunPush}}
	b.Structure.Kinds = []model.ProgramKind{{Slug: "cli", Name: "CLI"}, {Slug: "daemon", Name: "Daemon"}, {Slug: "library", Name: "Library"}, {Slug: "service", Name: "Service"}}
	b.Sources = []model.Source{{Slug: "effective-go", Kind: "guide", Title: "Effective Go", Locator: "https://go.dev/doc/effective_go",
		Attribution: "The Go authors", Verified: "2026-11-01"}}
	b.Rules = []model.Rule{
		{ID: "go.errors.4", Statement: "Hold gate.", Strength: model.Must, Status: model.Active, Origin: model.Authored,
			Sources: []model.Citation{{Ref: "effective-go", Backs: model.BacksStatement}}, Bindings: gate,
			Scope:      &model.RuleScope{Kinds: []string{"cli", "daemon"}},
			Exemptions: []model.Exemption{{Kinds: []string{"library"}, Reason: "It has no main package."}}},
		{ID: "go.errors.5", Statement: "Hold gate.", Strength: model.Must, Status: model.Proposed, Origin: model.Authored,
			Bindings: gate, Scope: &model.RuleScope{Kinds: []string{"cli"}}},
	}
}

// undecidedProject is a pin and a package that name no kind, over
// undecidedBook.
func undecidedProject(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := tableWorld(t)
	files := tableBook("book/", undecidedBook)
	files[".git"] = "gitdir: elsewhere\n"
	files[".gragas/pin.json"] = onePin(`"name":"example","source":"book"`, `"part:go"`)
	files["svc/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [go]\n")
	return w, w.Seed("proj", files)
}

// TestStatusListsTheRulesUndecidedForEachPackage: a pin and a package that
// name no kind each have a line with the rules that depend on one. Planted
// failure: status says no line, or one for the pin alone.
func TestStatusListsTheRulesUndecidedForEachPackage(t *testing.T) {
	t.Parallel()
	w, root := undecidedProject(t)
	p := w.Ports()
	got, err := coreapi.StatusAt(t.Context(), p, string(root), pinFile, coreapi.StatusAsk{Engine: "v1.0.0", Files: packages().Files, Contracts: p.Schema})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range got.NotChecked {
		if strings.HasPrefix(l, "kinds: ") {
			lines = append(lines, l)
		}
	}
	want := []string{
		"kinds: .gragas/pin.json names no kind, so these rules are undecided: go.errors.4",
		"kinds: svc names no kind, so these rules are undecided: go.errors.4",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("status's kinds lines = %q, want %q; all: %q", lines, want, got.NotChecked)
	}
}

// TestExplainOfAPathListsTheRulesUndecidedThere: the path of a package that
// names no kind lists the active rule that depends on one, and not the
// proposed one. Planted failures: none reaches the answer, or both do.
func TestExplainOfAPathListsTheRulesUndecidedThere(t *testing.T) {
	t.Parallel()
	w, root := undecidedProject(t)
	got, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), pinFile, []string{"svc"}, packages())
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.RuleID{"go.errors.4"}; !slices.Equal(got.Undecided, want) {
		t.Errorf("undecided = %q, want %q", got.Undecided, want)
	}
}
