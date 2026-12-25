package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// undecidedProject is a pin and a package that name no kind, over a book with
// an active and a proposed rule that depend on one.
func undecidedProject(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	proposed := rule("go.errors.5", "proposed", "task", "gate") + "    scope:\n      kinds: [cli]\n"
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	root := w.Seed("proj", map[string]string{
		".git":                               "gitdir: elsewhere\n",
		".gragas/pin.json":                   `{"format":1,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n",
		"svc/.gragas/manifest.json":          jsonLine("format: 1\nparts: [go]\n"),
		"book/rulebook.yaml":                 bookIdentity,
		"book/structure.yaml":                kindsStructure(),
		"book/sources.yaml":                  projSources,
		"book/language/go/rules/errors.yaml": goRules(errors4Rule(), proposed),
		"book/language/ts/rules/style.yaml":  "format: 3\npart: ts\nconcern: style\nrules: []\n",
	})
	return w, root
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
