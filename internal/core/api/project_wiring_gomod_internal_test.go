package coreapi

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestAGoCheckerNeedsAGoModuleAbove: a tool whose plugin says go_module gets no
// hook line and no run line where no go.mod lies in the project's folder or
// above it, and check says CI was not looked at, ending no run for it. A source
// checker installed with go install that says nothing gets its hook line, and
// check asks for its CI step.
//
// Risk: a person is told to add a command that fails in their CI, or a tool that
// needs no module is left out of their hook and CI.
func TestAGoCheckerNeedsAGoModuleAbove(t *testing.T) {
	t.Parallel()
	run := "lint run"
	tool := func(how string, targets ...plugin.Target) plugin.Tool {
		return plugin.Tool{Targets: targets, Wiring: &plugin.Wiring{Install: []string{"go", how, "example.test/lint@v1"}, RunLine: &run}}
	}
	silent := tool("install", plugin.TargetSource)
	needs := func(m plugin.Tool) plugin.Tool {
		yes, w := true, *m.Wiring
		w.GoModule, m.Wiring = &yes, &w
		return m
	}
	checker := needs(silent)
	file := &fstest.MapFile{Data: []byte("module example.test/m\n")}
	for name, c := range map[string]struct {
		m             plugin.Tool
		files         []string
		folder        string
		without, inCI bool
	}{
		"go.mod at the root":                 {m: checker, files: []string{"go.mod"}},
		"go.mod above the folder":            {m: checker, files: []string{"go.mod"}, folder: "a/b"},
		"go.mod between the root and it":     {m: checker, files: []string{"a/go.mod"}, folder: "a/b"},
		"go.mod below only":                  {m: checker, files: []string{"tools/go.mod"}, without: true},
		"go.work at the root, module below":  {m: checker, files: []string{"go.work", "tools/go.mod"}, without: true},
		"go.mod beside the folder":           {m: checker, files: []string{"other/go.mod"}, folder: "a", without: true},
		"says so, installed otherwise":       {m: needs(tool("run")), without: true},
		"go install of source, says nothing": {m: silent},
	} {
		repo := fstest.MapFS{}
		for _, f := range c.files {
			repo[f] = file
		}
		if c.folder != "" {
			repo[c.folder+"/x"] = file
		}
		why := noGoModule("lint", c.m, repo, c.folder)
		if (why != "") != c.without {
			t.Errorf("%s: %q, want without a module %v", name, why, c.without)
		}
	}

	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	var lines model.ProjectWiring
	if err := oneTool("lint", checker, ProjectWiringAsk{Line: line}, wired{repo: fstest.MapFS{}}, &lines); err != nil {
		t.Fatal(err)
	}
	const why = "no go.mod lies in this folder or above it, and the plugin of lint says that its tool needs one"
	if got := WithoutHook(lines); got != "no hook line runs lint ("+why+": run it in the module's folder)" {
		t.Errorf("init says %q", got)
	}
	if slices.ContainsFunc(lines.Lines, func(l model.WiringLine) bool { return l.Kind != model.WiringInstall }) || len(lines.Lines) == 0 {
		t.Errorf("want the install line alone: %+v", lines.Lines)
	}

	const flow = ".github/workflows/ci.yml"
	repo := fstest.MapFS{flow: {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: true\n")}}
	in := wiredProject{repo: repo, ask: ProjectAsk{
		Readers: Readers{Words: ShippedWords()},
		Tiers:   TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
	}}
	look := ciTools{
		book:   model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
		inPlay: []audit.Binding{{Rule: "a.b.1", Tool: "lint"}}, manifests: map[string]plugin.Tool{"lint": checker},
		waived: func(string) (string, bool) { return "", false }, today: "2026-12-24",
	}
	got := look.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
	row := "whether CI runs lint, which holds a.b.1, was not checked: " + why
	if got.Word() != model.Done || got.MustNotInCI != 1 || len(got.Findings) != 0 || len(got.NotChecked) != 1 || got.NotChecked[0].Msg != row || got.NotChecked[0].Tool != "" {
		t.Errorf("check ends %v: %+v", got.Word(), got)
	}

	// a plugin that says nothing gets its run line and its CI step, and check
	// judges that step
	var all model.ProjectWiring
	if err := oneTool("lint", silent, ProjectWiringAsk{Line: line}, wired{repo: fstest.MapFS{}}, &all); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []model.WiringKind{model.WiringRun, model.WiringCI} {
		if !slices.ContainsFunc(all.Lines, func(l model.WiringLine) bool { return l.Kind == kind }) || strings.Contains(WithoutHook(all), "go.mod") {
			t.Errorf("a plugin that says nothing gets no %s line: %q, %+v", kind, WithoutHook(all), all.Lines)
		}
	}
	look.manifests = map[string]plugin.Tool{"lint": silent}
	if got := look.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{}); len(got.Findings) != 1 || got.Findings[0].Kind != "not-judged" || len(got.NotChecked) != 0 {
		t.Errorf("check asks no CI step of a plugin that says nothing: %+v", got)
	}
	look.manifests = map[string]plugin.Tool{"lint": checker}

	// a held step and a waiver of a script's path are said as they are
	repo = fstest.MapFS{flow: {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: lint run\n")}}
	in.repo = repo
	if got := look.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{}); len(got.Wiring) != 1 || !got.Wiring[0].Present || len(got.NotChecked) != 0 || got.MustNotInCI != 0 {
		t.Errorf("a held step: %+v", got)
	}
	repo = fstest.MapFS{flow: {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: true\n")}, "x.sh": {Data: []byte("lint run\n")}}
	in.repo, in.ask.OpenHistory = repo, func() (port.History, error) { return filesListed{files: repo}, nil }
	look.skips = []model.Skip{skipAt("a.b.1", "x.sh", "2099-01-01")}
	if got := look.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{}); len(got.Exempt) != 1 || len(got.NotChecked) != 0 {
		t.Errorf("a waiver at a script's path: %+v", got)
	}
}
