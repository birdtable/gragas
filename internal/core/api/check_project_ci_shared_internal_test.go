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

const (
	sharedFlow = ".github/workflows/ci.yml"
	sharedAt   = "acme/ci/.github/workflows/go.yml@v1"
)

// sharedCheck is what check says of a project of files, where the must rule
// a.b.1 is held by the tool lint, run as "lint run".
func sharedCheck(t *testing.T, files fstest.MapFS, mask func(string) string, skips ...model.Skip) model.ProjectCheck {
	t.Helper()
	line := "{tool} run"
	c := ciTools{
		book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
		inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
		manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}},
		waived:    func(string) (string, bool) { return "", false },
		skips:     skips,
		today:     "2026-12-24",
	}
	flows := []string{sharedFlow, ".github/workflows/more.yml", ".github/workflows/own.yml"}
	in := wiredProject{repo: files, ask: ProjectAsk{
		Readers:     Readers{Words: ShippedWords()},
		Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): flows}}},
		OpenHistory: func() (port.History, error) { return filesListed{files: files}, nil },
	}}
	return c.gatheredCheck(t.Context(), in, mask, model.ProjectCheck{})
}

// sharedSaid is every text of got that a person reads.
func sharedSaid(got model.ProjectCheck) string {
	var out []string
	for _, f := range got.Findings {
		out = append(out, f.Msg, f.Fix)
	}
	for _, n := range got.NotChecked {
		out = append(out, n.Msg)
	}
	return strings.Join(out, "\n")
}

func asFile(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

// calling is a workflow with one job, gate, that calls sharedAt. more are lines
// of the job.
func calling(on string, more ...string) *fstest.MapFile {
	return asFile("on: " + on + "\njobs:\n  gate:\n    uses: " + sharedAt + "\n" + strings.Join(more, ""))
}

const sharedTasks = "tasks:\n" +
	"  style:\n    deps: [inner]\n" +
	"  inner:\n    cmds:\n      - task: deepest\n" +
	"  deepest: '{{.TOOLS}}/lint{{exeExt}} run'\n" +
	"  other:\n    cmds: [other-tool]\n" +
	"  ring:\n    cmds: [{task: gnir}]\n" +
	"  gnir:\n    deps: [{task: ring}]\n" +
	"  noted:\n    cmds:\n      - |\n        # lint is not run here\n        true\n"

// sameVerdict fails where got ends another way than before.
func sameVerdict(t *testing.T, name string, got, before model.ProjectCheck) {
	t.Helper()
	ids := func(p model.ProjectCheck) (out []string) {
		for _, f := range p.Findings {
			out = append(out, string(f.Kind)+" "+string(f.Rule))
		}
		return out
	}
	if !slices.Equal(ids(got), ids(before)) || got.MustNotInCI != before.MustNotInCI || len(got.NotChecked) != len(before.NotChecked) {
		t.Errorf("%s: the verdict moved: %+v, before %+v", name, got, before)
	}
}

// TestAJobThatCallsAnothersWorkflowIsNamedAndProvesNothing: the row of a tool no
// step runs names each job that calls a workflow by its repository's name, with the
// task it hands that runs the tool, if any, and when it runs; the verdict stays.
//
// Risk: a project is told no CI runs a tool that a shared workflow runs, or a
// task's name handed over turns a must rule green.
func TestAJobThatCallsAnothersWorkflowIsNamedAndProvesNothing(t *testing.T) {
	t.Parallel()
	plain := func(s string) string { return s }
	none := fstest.MapFS{sharedFlow: asFile("on: [push]\njobs:\n  gate:\n    runs-on: x\n    steps:\n      - run: \"true\"\n"), "Taskfile.yml": asFile(sharedTasks)}
	before := sharedCheck(t, none, plain)
	if said := sharedSaid(before); len(before.Findings) == 0 || !strings.Contains(said, `no CI step runs "lint run" (not run by `+sharedFlow+`)`) {
		t.Fatalf("no shared job: %+v", before)
	}
	const handed = "the job gate in " + sharedFlow + " hands the task style, which names lint, to " + sharedAt + ", on pull_request, push"
	const inside = ", and check can't see inside it"
	const unread = "runs another workflow, which gragas does not read; "
	const calls = "the job gate in " + sharedFlow + " calls " + sharedAt + ", on push"
	for _, c := range []struct {
		name  string
		flow  *fstest.MapFile
		tasks string
		want  []string
		not   []string
		// reason is today's, which stays before the form's words
		reason string
	}{
		{"a task handed over", calling("[pull_request, push]", "    with:\n      job: style\n"), sharedTasks, []string{handed + inside}, []string{"only if"}, unread},
		{"1, in a JSON list", calling("push", "    with:\n      extra: '[{\"task\": \"other\"}, {\"task\": \"style\"}]'\n"), sharedTasks, []string{"hands the task style, which names lint"}, []string{"task other", "tasks"}, unread},
		{"1, a list of names", calling("push", "    with:\n      extra: '[\"style\"]'\n"), sharedTasks, []string{"hands the task style"}, nil, unread},
		{"the if beside the task", calling("{pull_request: , push: }", "    if: github.ref == 'x'\n    with:\n      job: style\n"), sharedTasks, []string{handed + ", and only if github.ref == 'x'" + inside}, nil, unread},
		{"an if with no value", calling("push", "    if:\n"), sharedTasks, []string{calls + inside}, []string{"only if", "nil"}, unread},
		{"2, a plain false", calling("push", "    if: false\n"), sharedTasks, []string{calls + ", and only if false" + inside}, nil, unread},
		{"3a, another task", calling("push", "    with:\n      job: other\n      note: secret-value\n"), sharedTasks, []string{calls + inside}, []string{"hands", "secret-value"}, unread},
		{"3a, no input", calling("push"), sharedTasks, []string{calls + inside}, []string{"hands"}, unread},
		{"3a, a ring", calling("push", "    with:\n      job: ring\n"), sharedTasks, []string{calls + inside}, []string{"hands"}, unread},
		{"3a, a comment", calling("push", "    with:\n      job: noted\n"), sharedTasks, []string{calls + inside}, []string{"hands"}, unread},
		{"3a, no Taskfile", calling("push", "    with:\n      job: style\n"), "", []string{calls + inside}, []string{"hands"}, unread},
		{"3a, a schedule", calling("{schedule: [{cron: x}]}"), sharedTasks, []string{"calls " + sharedAt + ", on schedule" + inside}, nil, "not run by " + sharedFlow},
	} {
		tree := fstest.MapFS{sharedFlow: c.flow}
		if c.tasks != "" {
			tree["Taskfile.yml"] = asFile(c.tasks)
		}
		got := sharedCheck(t, tree, plain)
		said := sharedSaid(got)
		for _, want := range append(c.want, `no CI step check can read runs "lint run"`, c.reason) {
			if !strings.Contains(said, want) {
				t.Errorf("%s: %q is not said in %s", c.name, want, said)
			}
		}
		for _, not := range c.not {
			if strings.Contains(said, not) {
				t.Errorf("%s: %q is said in %s", c.name, not, said)
			}
		}
		sameVerdict(t, c.name, got, before)
	}
}

// TestTheSharedJobsWordsAreAddedToWhatElseIsSaid: two jobs are both named; a CI
// file that cannot be read is named still; a step that holds the tool and a
// workflow of the project's own bring no word of the form; a name the mask hides
// is not printed.
//
// Risk: one reason takes another's place, or the row prints what is masked.
func TestTheSharedJobsWordsAreAddedToWhatElseIsSaid(t *testing.T) {
	t.Parallel()
	plain := func(s string) string { return s }
	task := asFile(sharedTasks)
	two := sharedCheck(t, fstest.MapFS{
		sharedFlow: calling("push", "    with:\n      job: style\n"), ".github/workflows/more.yml": calling("push"), "Taskfile.yml": task,
	}, plain)
	for _, want := range []string{"gate in " + sharedFlow + " hands the task style", "gate in .github/workflows/more.yml calls " + sharedAt} {
		if !strings.Contains(sharedSaid(two), want) {
			t.Errorf("two jobs: %q is not said in %s", want, sharedSaid(two))
		}
	}
	broken := sharedCheck(t, fstest.MapFS{sharedFlow: calling("push"), ".github/workflows/more.yml": asFile("- a\n")}, plain)
	if said := sharedSaid(broken); !strings.Contains(said, "more.yml cannot be read") || !strings.Contains(said, "calls "+sharedAt) {
		t.Errorf("a file that cannot be read: %s", said)
	}
	own := sharedCheck(t, fstest.MapFS{
		sharedFlow: asFile("on: [push]\njobs:\n  gate:\n    uses: ./.github/workflows/own.yml\n    with:\n      job: style\n"), "Taskfile.yml": task,
	}, plain)
	if said := sharedSaid(own); !strings.Contains(said, "no CI step runs") || strings.Contains(said, "inside") {
		t.Errorf("a workflow of the project's own: %s", said)
	}
	held := sharedCheck(t, fstest.MapFS{
		sharedFlow:                   calling("push", "    with:\n      job: style\n"),
		".github/workflows/more.yml": asFile("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: lint run\n"),
		"Taskfile.yml":               task,
	}, plain)
	if len(held.Findings) != 0 || len(held.Wiring) != 1 || strings.Contains(sharedSaid(held), "inside") {
		t.Errorf("a step holds the tool: %+v", held)
	}
	mask := func(s string) string { return strings.ReplaceAll(s, "acme", "x") }
	hidden := sharedCheck(t, fstest.MapFS{sharedFlow: calling("push", "    with:\n      job: style\n"), "Taskfile.yml": task}, mask)
	if said := sharedSaid(hidden); strings.Contains(said, "acme") || !strings.Contains(said, heldWiring) {
		t.Errorf("a masked name: %s", said)
	}
}

// TestAWaiverAtTheTaskfileClearsTheRuleTheFixNamesItFor: the fix of a tool a
// handed task runs names the Taskfile, and a waiver at that path clears the rule.
//
// Risk: the fix sends a person to write a waiver that clears nothing.
func TestAWaiverAtTheTaskfileClearsTheRuleTheFixNamesItFor(t *testing.T) {
	t.Parallel()
	plain := func(s string) string { return s }
	tree := fstest.MapFS{sharedFlow: calling("push", "    with:\n      job: style\n"), "Taskfile.yml": asFile(sharedTasks)}
	red := sharedCheck(t, tree, plain)
	if said := sharedSaid(red); !strings.Contains(said, "whose path is Taskfile.yml") {
		t.Errorf("the fix: %s", said)
	}
	waived := sharedCheck(t, tree, plain, skipAt("a.b.1", "Taskfile.yml", "2099-01-01"))
	if len(waived.Findings) != 0 || len(waived.Exempt) != 1 || waived.MustNotInCI != 0 {
		t.Errorf("waived at the Taskfile: %+v", waived)
	}
}
