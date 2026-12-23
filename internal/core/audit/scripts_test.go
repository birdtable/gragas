package audit_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// scriptRun checks the folder gate of a tree given as path and text in turn,
// and answers the files found and the rows.
func scriptRun(uncalled []model.UncalledScript, pairs ...string) ([]string, string) {
	tree := fstest.MapFS{}
	in := audit.ScriptInput{Folders: []string{"gate"}, Uncalled: uncalled, Src: tree, TaskFiles: []string{"Taskfile.yml"},
		Tiers: []string{"commit", "full"}, Hooks: []string{"lefthook.yml"}, Today: "2026-06-01",
		Read: func(n string) (string, error) { b, err := fs.ReadFile(tree, n); return string(b), err }}
	for pair := range slices.Chunk(pairs, 2) {
		tree[pair[0]] = &fstest.MapFile{Data: []byte(strings.Join(pair[1:], ""))}
		in.Tracked = append(in.Tracked, pair[0])
	}
	slices.Sort(in.Tracked)
	fs, ns := audit.CheckScripts(audit.RepoRules{audit.KeyScripts: "x.y.1"}, in)
	var files []string
	for _, f := range fs {
		files = append(files, f.File)
	}
	var why []string
	for _, n := range ns {
		why = append(why, n.Why)
	}
	return files, strings.Join(why, "; ")
}

const flow = ".github/workflows/ci.yml"

func runs(line string) string { return "jobs:\n  a:\n    steps:\n      - run: " + line + "\n" }

func TestAScriptNothingCallsIsFound(t *testing.T) {
	t.Parallel()
	got, why := scriptRun(nil, flow, runs("./gate/used.sh"), "gate/used.sh", "true\n", "gate/dead.sh", "true\n", "other/x.sh", "true\n")
	if !slices.Equal(got, []string{"gate/dead.sh"}) || why != "" {
		t.Errorf("found %v, rows %q", got, why)
	}
}

// TestAScriptReachedIsNotFound: each way to a file counts, to any depth.
func TestAScriptReachedIsNotFound(t *testing.T) {
	t.Parallel()
	for name, tree := range map[string][]string{
		"a hook file":       {"lefthook.yml", "pre-push:\n  commands:\n    a:\n      run: sh gate/a.sh\n"},
		"a husky hook":      {".husky/pre-commit", "./gate/a.sh\n"},
		"a tier":            {"Taskfile.yml", "tasks:\n  full:\n    cmds: [bash gate/a.sh]\n"},
		"a tier's dep":      {"Taskfile.yml", "tasks:\n  full:\n    deps: [x]\n  x:\n    cmds: [gate/a.sh]\n"},
		"a task call":       {"Taskfile.yml", "tasks:\n  y:\n    cmds: [gate/a.sh]\n", flow, runs("task y")},
		"an included task":  {"Taskfile.yml", "includes:\n  g: tools\ntasks: {}\n", "tools/Taskfile.yml", "tasks:\n  y:\n    cmds: [gate/a.sh]\n", flow, runs("task g:y")},
		"a package script":  {"package.json", `{"scripts": {"lint": "node gate/a.sh"}}`, flow, runs("npm run lint")},
		"a called script":   {flow, runs("bash tools/run.sh"), "tools/run.sh", "gate/a.sh\n"},
		"a sibling":         {flow, runs("gate/b.sh"), "gate/b.sh", `. "$(dirname "$0")/a.sh"` + "\n"},
		"a glob":            {flow, runs("for f in gate/*.sh; do $f; done")},
		"the folder":        {flow, runs("go run ./gate")},
		"a Go pattern":      {flow, runs("go vet ./gate/...")},
		"a Go test file":    {flow, runs("gate/a.sh"), "gate/x_test.go", "package x\n"},
		"a root variable":   {flow, runs(`"$GITHUB_WORKSPACE/gate/a.sh"`)},
		"the task variable": {"Taskfile.yml", "tasks:\n  full:\n    cmds: ['{{.TASK_EXE}} y']\n  y:\n    cmds: ['{{.ROOT_DIR}}/gate/a.sh']\n"},
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

// TestAWayThatIsNotReadGivesNoFinding: a row says why, and no script is judged.
func TestAWayThatIsNotReadGivesNoFinding(t *testing.T) {
	t.Parallel()
	for name, tree := range map[string][]string{
		"a local action":   {flow, "jobs:\n  a:\n    steps:\n      - uses: ./.github/actions/x\n"},
		"a computed path":  {flow, runs("bash gate/$NAME.sh")},
		"an unread task":   {flow, runs("task nope")},
		"an include":       {"Taskfile.yml", "includes:\n  g: nope\ntasks: {}\n"},
		"a workflow":       {flow, "a: [\n"},
		"a package script": {flow, runs("npm run nope")},
		"remote hooks":     {"lefthook.yml", "remotes: []\n"},
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || !strings.Contains(why, "no script was judged") {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

func TestAnUncalledRowHoldsUntilItsDate(t *testing.T) {
	t.Parallel()
	row := []model.UncalledScript{{Path: "gate/a.sh", Reason: "people", Until: "2026-06-01"}}
	if got, why := scriptRun(row, "gate/a.sh", "true\n"); len(got) != 0 || !strings.Contains(why, "exempt until 2026-06-01") {
		t.Errorf("a live row: found %v, rows %q", got, why)
	}
	row[0].Until = "2026-05-31"
	if got, _ := scriptRun(row, "gate/a.sh", "true\n"); !slices.Equal(got, []string{"gate/a.sh"}) {
		t.Errorf("an ended row: found %v", got)
	}
}

func TestNoFolderNamedIsNotAsked(t *testing.T) {
	t.Parallel()
	fs, ns := audit.CheckScripts(audit.RepoRules{audit.KeyScripts: "x.y.1"}, audit.ScriptInput{Tracked: []string{"gate/a.sh"}})
	if len(fs) != 0 || len(ns) != 1 || !strings.Contains(ns[0].Why, "no check_folders") {
		t.Errorf("found %v, rows %v", fs, ns)
	}
}
