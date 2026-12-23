package coreapi_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// gatesRule is one active rule of the gates part that no tool binds, as the rules the tier table cites are.
func gatesRule(id string) string {
	return "  - id: " + id + "\n    statement: Hold " + id + ".\n    strength: must\n    status: active\n    origin: authored\n" +
		"    sources:\n      - {ref: effective-go, backs: rule}\n"
}

// heldUnderTiers checks a project of the gates part whose checks file holds one entry for each of rules, each run by
// the pre-push hook, over files and against the tier table gragas carries.
func heldUnderTiers(t *testing.T, files map[string]string, rules ...string) model.ProjectCheck {
	t.Helper()
	tt := coreapi.LoadTiers(embedded(t).Ports().Assets)
	if tt.Refused != "" {
		t.Fatalf("the embedded tier table is refused: %q", tt.Refused)
	}
	entries := make([]string, len(rules))
	for i, r := range rules {
		entries[i] = `{"rule":"` + r + `","command":"make tiers","wired":{"file":".husky/pre-push","name":""}}`
	}
	files[".husky/pre-push"] = "task pre-push\nmake tiers\n"
	files[checksFile] = jsonLine(`{"format":1,"checks":[` + strings.Join(entries, ",") + `]}`)
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	book := w.Seed("book", map[string]string{
		"rulebook.yaml": bookIdentity, "sources.yaml": projSources,
		"structure.yaml": "format: 3\nlayers:\n  - slug: process\n    name: Process\n    parts:\n      - slug: gates\n        name: Gates\n" +
			"        concerns:\n          - {slug: command, name: Command}\n          - {slug: hooks, name: Hooks}\nkinds: []\n",
		"process/gates/rules/command.yaml": "format: 3\npart: gates\nconcern: command\nrules:\n" + gatesRule("gates.command.1") + gatesRule("gates.command.2"),
		"process/gates/rules/hooks.yaml":   "format: 3\npart: gates\nconcern: hooks\nrules:\n" + gatesRule("gates.hooks.1") + gatesRule("gates.hooks.4"),
	})
	l := project.Loaded{Root: w.Seed("proj", files), Rulebook: book, PinPath: ".gragas/pin.json",
		Pin: model.Pin{Rulebook: "example", Source: "book", Tags: model.DeclaredTags([]string{"gates"}, nil), Format: 1}}
	names := coreapi.ProjectNames{Checks: checksFile}
	var err error
	if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
		t.Fatalf("the checks file was refused: %v", err)
	}
	a := asked()
	a.Files, a.Tiers = names, tt
	got, err := coreapi.CheckProjectLoaded(t.Context(), w.Ports(), l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Planted failure: a Go project whose Taskfile has no full tier says its own check holds gates.command.1, and the rule
// is counted as held beside the finding that it is not.
func TestAnEntryForARuleTheTierContractHoldsHasNoEffect(t *testing.T) {
	t.Parallel()
	clean, err := os.ReadFile("testdata/tiers/clean/Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	from, to, ok := strings.Cut(string(clean), "  full:\n")
	_, to, ok2 := strings.Cut(to, "  landing:\n")
	if !ok || !ok2 {
		t.Fatal("the clean Taskfile has no full task before its landing task")
	}
	for name, c := range map[string]struct {
		task  string
		found bool
	}{
		"no full task":  {from + "  landing:\n" + to, true},
		"a clean one":   {string(clean), false},
		"no Taskfile":   {"", true},
		"not a mapping": {"- no mapping\n", false},
	} {
		files := map[string]string{"go.mod": "module example.org/p\n", ".gragas/systems": "linux/amd64 darwin/arm64\n"}
		if c.task != "" {
			files["Taskfile.yml"] = c.task
		}
		got := heldUnderTiers(t, files, "gates.command.1", "gates.command.2", "gates.hooks.1", "gates.hooks.4")
		want := []string{"gates.command.1 no-effect", "gates.command.2 wired", "gates.hooks.1 no-effect", "gates.hooks.4 no-effect"}
		if !slices.Equal(heldStates(got), want) {
			t.Errorf("%s: states = %v, want %v", name, heldStates(got), want)
		}
		if held := got.HeldByOwnCheck(); !slices.Equal(held, []string{"gates.command.2"}) {
			t.Errorf("%s: held = %v, want the one rule the table does not cite", name, held)
		}
		found := slices.ContainsFunc(ofKind(got, model.GateTierContract), func(f model.GateFinding) bool { return strings.HasPrefix(f.Msg, "gates.command.1 ") })
		if found != c.found {
			t.Errorf("%s: a tier-contract finding of gates.command.1 = %v, want %v: %+v", name, found, c.found, got.Findings)
		}
	}
}

// Planted failure: a tree the contract is not in play in has its own check of those rules called one with no effect,
// so nothing holds them there and nothing says so.
func TestAnEntryForATierRuleCountsWhereTheContractIsNotInPlay(t *testing.T) {
	t.Parallel()
	rules := []string{"gates.command.1", "gates.hooks.1", "gates.hooks.4"}
	got := heldUnderTiers(t, map[string]string{"package.json": "{}\n"}, rules...)
	if held := got.HeldByOwnCheck(); !slices.Equal(held, rules) {
		t.Errorf("held = %v, want %v: %v", held, rules, heldStates(got))
	}
	if f := ofKind(got, model.GateTierContract); len(f) != 0 {
		t.Errorf("tier findings = %+v, want none", f)
	}
}
