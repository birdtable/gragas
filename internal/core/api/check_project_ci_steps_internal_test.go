package coreapi

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// filesListed is a history that lists these files and answers nothing else.
type filesListed struct {
	port.History
	files fstest.MapFS
}

func (l filesListed) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	var out []model.Entry
	for name := range l.files {
		out = append(out, model.Entry{Path: name})
	}
	return out, nil
}

// TestTheCIStepCheckReadsFromTheProjectsFolderThroughNoLink: a waiver's file is
// looked for from the project's folder and through no link, a tool with no
// plugin is told with the rules it holds, and with no workflow a missing step
// is printed alone. Risk: a file at the root clears a rule of a project below
// it, or a link's far end reads as run.
func TestTheCIStepCheckReadsFromTheProjectsFolderThroughNoLink(t *testing.T) {
	t.Parallel()
	const flow, script = ".github/workflows/ci.yml", "lint run\n"
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	line := "{tool} run"
	book := model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}}
	check := func(repo fstest.MapFS, folder, tool string) model.ProjectCheck {
		c := ciTools{
			book: book, inPlay: []audit.Binding{{Rule: "a.b.1", Tool: tool}},
			manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}},
			waived:    func(string) (string, bool) { return "", false },
			skips:     []model.Skip{skipAt("a.b.1", "x.sh", "2099-01-01")},
			today:     "2026-12-24",
		}
		in := wiredProject{l: project.Loaded{Folder: folder}, repo: repo, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow, ".gitlab-ci.yml"}}}},
			OpenHistory: func() (port.History, error) { return filesListed{files: repo}, nil },
		}}
		return c.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
	}
	ci := file("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n")
	if got := check(fstest.MapFS{flow: ci, "web/x.sh": file(script)}, "web", "lint"); len(got.Findings) != 0 || len(got.Exempt) != 1 {
		t.Errorf("a waiver at a file of the project's folder: %+v", got)
	}
	if got := check(fstest.MapFS{flow: ci, "x.sh": file(script)}, "web", "lint"); len(got.Findings) != 1 {
		t.Errorf("a waiver at a file of the root, the project below it: %+v", got)
	}
	linked := fstest.MapFS{flow: ci, "x.sh": {Data: []byte("y.sh"), Mode: fs.ModeSymlink}, "y.sh": file(script)}
	if got := check(linked, "", "lint"); len(got.Findings) != 1 {
		t.Errorf("a waiver at a link: %+v", got)
	}
	if got := check(fstest.MapFS{".gitlab-ci.yml": file("a:\n  script: [\"true\"]\n")}, "", "lint"); len(got.Findings) != 0 || got.MustNotInCI != 1 || len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Msg, ".gitlab-ci.yml") {
		t.Errorf("only another system's CI file: %+v", got)
	}
	if got := check(fstest.MapFS{flow: ci}, "", "other"); len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Msg, "a.b.1") {
		t.Errorf("a tool with no plugin: %+v", got)
	}
	call := file("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make lint\n")
	tree := fstest.MapFS{flow: call, "Makefile": {Data: []byte("other.mk"), Mode: fs.ModeSymlink}, "other.mk": file(".PHONY: lint\nlint:\n\tlint run\n")}
	if held, called := calledInCI(ShippedWords().read, tree, "", []string{flow}, "lint run"); held != "" || !strings.Contains(called.Why, "a link") {
		t.Errorf("a Makefile that is a link: held %q, %+v", held, called)
	}
}

// gatheredCheck is what check says of CI, with the rules no step runs gathered as the
// whole check gathers them.
func (c ciTools) gatheredCheck(ctx context.Context, in wiredProject, mask func(string) string, out model.ProjectCheck) model.ProjectCheck {
	out, rows := c.check(ctx, in, mask, out)
	return notJudgedByAny(out, rows)
}

// TestACICallNotFollowedThatNamesTheToolIsListedAndNotCounted: such a call is a
// not-checked line that names the rule, never a step seen; a followed call that
// runs the command wins, and a waiver clears. Risk: a rule reads as held on a
// word in a file, or a followed step is answered "cannot be told".
func TestACICallNotFollowedThatNamesTheToolIsListedAndNotCounted(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	line := "{tool} run"
	check := func(run, waived string) model.ProjectCheck {
		repo := fstest.MapFS{
			flow:           file("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: |\n          " + run + "\n"),
			"Taskfile.yml": file("tasks:\n  lint:\n    cmds: [lint run]\n"),
			"x.sh":         file("lint run\n"),
		}
		c := ciTools{
			book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
			inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
			manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}},
			waived:    func(string) (string, bool) { return "", false },
			skips:     []model.Skip{skipAt("a.b.1", waived, "2099-01-01")},
			today:     "2026-12-24",
		}
		in := wiredProject{repo: repo, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
			OpenHistory: func() (port.History, error) { return filesListed{files: repo}, nil },
		}}
		return c.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
	}
	for _, run := range []string{"task lint", "lint\n          task lint"} {
		got := check(run, "none")
		if len(got.Findings) != 0 || len(got.Wiring) != 0 || len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Msg, "a.b.1") ||
			!strings.Contains(got.NotChecked[0].Msg, "Taskfile.yml:2") {
			t.Errorf("%q: %+v", run, got)
		}
	}
	if got := check("lint run\n          task lint", "none"); len(got.Wiring) != 1 || !got.Wiring[0].Present || len(got.NotChecked) != 0 {
		t.Errorf("a followed step that runs it, and a task: %+v", got)
	}
	if got := check("task lint", "x.sh"); len(got.NotChecked) != 0 || len(got.Exempt) != 1 {
		t.Errorf("a task, waived: %+v", got)
	}
}

// TestAToolWithNoCommandForTheWholeTreeSaysWhyCIWasNotChecked: a run line that
// reads the staged files alone is no command for CI, and the row says so.
//
// Risk: a row that ends on its colon tells a person nothing to mend.
func TestAToolWithNoCommandForTheWholeTreeSaysWhyCIWasNotChecked(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	line := "{tool} run --staged"
	c := ciTools{
		book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
		inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
		manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}},
		waived:    func(string) (string, bool) { return "", false },
		today:     "2026-12-24",
	}
	in := wiredProject{repo: fstest.MapFS{}, ask: ProjectAsk{
		Readers: Readers{Words: ShippedWords()},
		Tiers:   TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
	}}
	got := c.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
	const row = "whether CI runs lint, which holds a.b.1, was not checked: its plugin gives no command that reads the whole tree"
	if len(got.NotChecked) != 1 || got.NotChecked[0].Msg != row {
		t.Errorf("got %+v", got.NotChecked)
	}
}

// TestTheWholeJobIsNamedWhereInitPrintsIt: check names the job init prints for
// gragas.yml only where init prints it so: at the root, with that file there and
// every CI file opened. Risk: check sends a person to a job init does not print,
// or says nothing of the one it does.
func TestTheWholeJobIsNamedWhereInitPrintsIt(t *testing.T) {
	t.Parallel()
	there := []string{ownWorkflow}
	for name, c := range map[string]struct {
		folder string
		seen   ciSeen
		says   bool
	}{
		"at the root":             {"", ciSeen{read: there}, true},
		"at the root, as a dot":   {".", ciSeen{read: there}, true},
		"with no such file":       {"", ciSeen{read: []string{workflowsFolder + "/test.yml"}}, false},
		"below the root":          {"apps/quux", ciSeen{read: there}, false},
		"a CI file is not opened": {"", ciSeen{read: there, broken: there}, false},
		"a CI file runs the line": {"", ciSeen{read: there, held: ownWorkflow}, false},
	} {
		if got := wholeWorkflow(project.Words{Workflow: "name: gragas\n"}, c.folder, c.seen); (got != "") != c.says {
			t.Errorf("%s: %q, want the job named %v", name, got, c.says)
		}
	}
}
