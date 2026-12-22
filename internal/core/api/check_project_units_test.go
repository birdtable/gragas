package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// kindsStructure is projStructure with the program kinds a pin declares.
func kindsStructure() string {
	return strings.Replace(projStructure, "kinds: []\n", `kinds:
  - {slug: cli, name: CLI}
  - {slug: daemon, name: Daemon}
  - {slug: library, name: Library}
  - {slug: service, name: Service}
`, 1)
}

// errors4Rule is go.errors.4 as the rulebook has it, bound to task's gate:
// scoped to cli and daemon, exempt for a library.
func errors4Rule() string {
	return rule("go.errors.4", "active", "task", "gate") +
		"    scope:\n      kinds: [cli, daemon]\n    exemptions:\n      - kinds: [library]\n        reason: It has no main package.\n"
}

// kindsProject is projectOf over kindsStructure, the pin declaring kinds.
func kindsProject(t *testing.T, goFile string, files map[string]string, kinds ...string) (projWorld, project.Loaded) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	book := w.Seed("book", map[string]string{
		"rulebook.yaml": bookIdentity, "structure.yaml": kindsStructure(), "sources.yaml": projSources,
		"language/go/rules/errors.yaml": goFile,
		"language/ts/rules/style.yaml":  "format: 3\npart: ts\nconcern: style\nrules: []\n",
	})
	root := w.Seed("proj", files)
	return projWorld{w, book, root}, project.Loaded{Root: root, Rulebook: book, PinPath: ".gragas/pin.json",
		Pin: model.Pin{Rulebook: "example", Source: "book", Tags: model.DeclaredTags([]string{"go"}, kinds), Format: 1}}
}

// packages asks with the manifest named, so each folder holding one is a unit.
func packages() coreapi.ProjectAsk {
	a := asked()
	a.Files.Manifest = ".gragas/manifest.json"
	return a
}

func fixesOf(p model.ProjectCheck) []string {
	var out []string
	for _, f := range ofKind(p, model.GateToolConfig) {
		out = append(out, f.Fix)
	}
	return out
}

// Planted failures: a rule scoped by kind is judged where no kind of it is
// declared; a kind exemption is missed where its kind is declared, or not
// counted; a shared kind is read as all of them.
func TestCheckProjectReadsARulesKindsAgainstThePins(t *testing.T) {
	t.Parallel()
	lacking := map[string]string{"Taskfile.yml": taskfileWith}
	cases := []struct {
		name     string
		kinds    []string
		findings int
		exempt   string
	}{
		{"a kind the scope lacks is out of scope", []string{"service"}, 0, ""},
		{"one shared kind holds", []string{"service", "cli"}, 1, ""},
		{"a declared kind the rule exempts lifts it", []string{"cli", "library"}, 0,
			"go.errors.4: exempt in the repository's root (kind library): It has no main package."},
	}
	for _, c := range cases {
		w, l := kindsProject(t, goRules(errors4Rule()), lacking, c.kinds...)
		got, err := checkIn(t, w, l, asked())
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if f := ofKind(got, model.GateToolConfig); len(f) != c.findings {
			t.Errorf("%s: findings = %+v, want %d", c.name, f, c.findings)
		}
		var want []string
		if c.exempt != "" {
			want = []string{c.exempt}
		}
		if !slices.Equal(got.Exempt, want) {
			t.Errorf("%s: exempt = %q, want %q", c.name, got.Exempt, want)
		}
	}
}

// Planted failures: a pin with no kinds drops the rules scoped by kind, or
// narrows them and says nothing.
func TestCheckProjectWithNoKindsNarrowsNothingAndSaysSo(t *testing.T) {
	t.Parallel()
	w, l := kindsProject(t, goRules(errors4Rule(), rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith})
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	// a tool-config finding names its rule at the head of its message
	if f := ofKind(got, model.GateToolConfig); len(f) != 1 || !strings.HasPrefix(f[0].Msg, "go.errors.4 (") {
		t.Errorf("findings = %+v, want go.errors.4's alone", got.Findings)
	}
	var row string
	for _, n := range got.NotChecked {
		if strings.HasPrefix(n.Msg, "kinds: ") {
			row = n.Msg
		}
	}
	if !strings.Contains(row, ".gragas/pin.json declares no kinds, so 1 rule(s) scoped or exempted by kind were not narrowed") {
		t.Errorf("rows = %+v, want the kinds row counting one rule", got.NotChecked)
	}
}

// Planted failure: the kinds row is said when no rule is scoped by kind.
func TestCheckProjectWithNoKindsAndNoKindRuleSaysNothingOfKinds(t *testing.T) {
	t.Parallel()
	w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"Taskfile.yml": taskfileWith})
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range got.NotChecked {
		if strings.HasPrefix(n.Msg, "kinds: ") {
			t.Errorf("a kinds row with no rule scoped by kind: %q", n.Msg)
		}
	}
}

// Planted failure: a kind the structure lacks is judged as no kind.
func TestCheckProjectRefusesAKindTheBookLacks(t *testing.T) {
	t.Parallel()
	w, l := kindsProject(t, goRules(errors4Rule()), map[string]string{"Taskfile.yml": taskfileWith}, "cli", "web-app")
	_, err := checkIn(t, w, l, asked())
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "declares the kind web-app") {
		t.Fatalf("err = %v, want not ready naming web-app", err)
	}
}

// Planted failures: a package is judged with the pin's kinds, not its own;
// a package's finding is reported against the root's config; an exempt
// package is still judged; the root's exemption is not said; a package whose
// kinds the rule's scope lacks is said to be exempt, when it is out of scope
// (project.Scope.Applies reads the scope before the exemptions).
func TestCheckProjectJudgesEachPackageByItsOwnKinds(t *testing.T) {
	t.Parallel()
	w, l := kindsProject(t, goRules(errors4Rule()), map[string]string{
		"Taskfile.yml":                   taskfileWith,
		"pkg-cli/.gragas/manifest.json":  jsonLine("format: 1\nparts: [go]\nkinds: [cli]\n"),
		"pkg-cli/Taskfile.yml":           taskfileWith,
		"pkg-lib/.gragas/manifest.json":  jsonLine("format: 1\nparts: [go]\nkinds: [library]\n"),
		"pkg-lib/Taskfile.yml":           taskfileWith,
		"pkg-none/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
	}, "cli", "library")
	got, err := checkIn(t, w, l, packages())
	if err != nil {
		t.Fatal(err)
	}
	if fixes := fixesOf(got); len(fixes) != 1 || !strings.Contains(fixes[0], "pkg-cli/Taskfile.yml") {
		t.Errorf("fixes = %q, want one, for pkg-cli/Taskfile.yml", fixes)
	}
	want := []string{
		"go.errors.4: exempt in the repository's root (kind library): It has no main package.",
		"go.errors.4: exempt in pkg-none (kind library): It has no main package.",
	}
	if !slices.Equal(got.Exempt, want) {
		t.Errorf("exempt = %q, want %q", got.Exempt, want)
	}
}

// Planted failure: a package's config is held to the rules of the folders it
// does not govern, or the root's config is not held for a package with none.
func TestCheckProjectHoldsAPackagesConfigToItsOwnFolder(t *testing.T) {
	t.Parallel()
	w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{
		"Taskfile.yml":                "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n",
		"pkg-a/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
		"pkg-a/Taskfile.yml":          "version: '3'\ntasks:\n  gate: {cmds: [echo]}\n",
		"pkg-b/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
	})
	got, err := checkIn(t, w, l, packages())
	if err != nil {
		t.Fatal(err)
	}
	if fixes := fixesOf(got); len(fixes) != 1 || !strings.Contains(fixes[0], "in Taskfile.yml") {
		t.Errorf("fixes = %q, want one, for the root's Taskfile.yml", fixes)
	}
}

// Planted failure: a manifest that names a kind the pin does not is judged
// with it, or dropped silently.
func TestCheckProjectAManifestThatWidensThePinIsNotReady(t *testing.T) {
	t.Parallel()
	w, l := kindsProject(t, goRules(errors4Rule()), map[string]string{
		"Taskfile.yml":                  taskfileWith,
		"pkg-cli/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\nkinds: [daemon]\n"),
	}, "cli")
	_, err := checkIn(t, w, l, packages())
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "pkg-cli/.gragas/manifest.json") {
		t.Fatalf("err = %v, want not ready naming the manifest", err)
	}
}

// walkRow is the row a check says when a walk of the work tree found its
// packages, "" when it says none.
func walkRow(p model.ProjectCheck) string {
	for _, n := range p.NotChecked {
		if strings.HasPrefix(n.Msg, "packages: ") {
			return n.Msg
		}
	}
	return ""
}

// Planted failures: packages a walk of the work tree found pass in silence,
// when the history is absent or will not open; or the row is said when git's
// index was read, or when the walk found no package, so found what the index
// would have.
func TestCheckProjectSaysWhenAWalkOfTheWorkTreeFoundThePackages(t *testing.T) {
	t.Parallel()
	two := map[string]string{
		"Taskfile.yml":                taskfileWith,
		"pkg-a/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
		"pkg-b/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
	}
	none := map[string]string{"Taskfile.yml": taskfileWith}
	walked := "packages: git's index could not be read, so 2 package(s) were found by a walk of the work tree, which counts a manifest git does not track"
	cases := []struct {
		name  string
		files map[string]string
		open  func(w projWorld, l project.Loaded) func() (port.History, error)
		want  string
	}{
		{"no history", two, func(projWorld, project.Loaded) func() (port.History, error) { return nil }, walked},
		{"a history that will not open", two, func(projWorld, project.Loaded) func() (port.History, error) {
			return func() (port.History, error) { return nil, errors.New("not a repository") }
		}, walked},
		{"git's index read", two, func(w projWorld, l project.Loaded) func() (port.History, error) {
			w.SeedRepo(l.Root, porttest.Repo{Index: two})
			return func() (port.History, error) { return w.Ports().History, nil }
		}, ""},
		{"a walk that found no package", none, func(projWorld, project.Loaded) func() (port.History, error) { return nil }, ""},
	}
	for _, c := range cases {
		w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "gate")), c.files)
		a := packages()
		a.OpenHistory = c.open(w, l)
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if row := walkRow(got); row != c.want {
			t.Errorf("%s: row = %q, want %q", c.name, row, c.want)
		}
	}
}

// Planted failure: a path of a scope or an exemption that pathglob cannot
// read is taken as matching no folder, which drops the rule, or lifts
// nothing, in silence.
func TestCheckProjectRefusesAPathItCannotReadAsAGlob(t *testing.T) {
	t.Parallel()
	for name, extra := range map[string]string{
		"in the scope":    "    scope:\n      paths: [\"pkg/[ab]\"]\n",
		"in an exemption": "    exemptions:\n      - paths: [\"pkg/[ab]\"]\n        reason: It is generated.\n",
	} {
		w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "gate")+extra), map[string]string{"Taskfile.yml": taskfileWith})
		_, err := checkIn(t, w, l, asked())
		if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "rule go.errors.1") || !strings.Contains(err.Error(), `"pkg/[ab]"`) {
			t.Errorf("%s: err = %v, want not ready naming go.errors.1 and its glob", name, err)
		}
	}
}
