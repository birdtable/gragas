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

// newCIRun is scriptRun over a tree whose .gitlab-ci.yml is new in the change,
// with a script beside it that nothing names.
func newCIRun(uncalled []model.UncalledScript, pairs ...string) ([]string, []audit.NotChecked) {
	tree := fstest.MapFS{}
	in := audit.ScriptInput{Folders: []string{"gate"}, Src: tree, TaskFiles: []string{"Taskfile.yml"}, Tiers: []string{"full"},
		Today: "2026-06-01", NewCI: true, Uncalled: uncalled,
		Read: func(n string) (string, error) { b, err := fs.ReadFile(tree, n); return string(b), err }}
	for pair := range slices.Chunk(append(pairs, "gate/dead.sh", "true\n"), 2) {
		tree[pair[0]] = &fstest.MapFile{Data: []byte(pair[1])}
		in.Tracked = append(in.Tracked, pair[0])
	}
	slices.Sort(in.Tracked)
	found, rows := audit.CheckScripts(audit.RepoRules{audit.KeyScripts: "x.y.1"}, in)
	var files []string
	for _, f := range found {
		files = append(files, f.File)
	}
	return files, rows
}

func job(line string) string {
	return "stages: [gate]\njob:\n  stage: gate\n  script:\n    - " + line + "\n"
}

// TestAScriptANewGitLabCIReachesIsARow: each way to a script is followed from
// the new file, and one that nothing reaches stays a finding beside it. Risk: a
// project that adds GitLab's CI is told that nothing calls what its CI calls.
func TestAScriptANewGitLabCIReachesIsARow(t *testing.T) {
	t.Parallel()
	const ci = ".gitlab-ci.yml"
	for name, c := range map[string]struct{ tree, rows []string }{
		"make":             {[]string{ci, job("make check"), "Makefile", "check:\n\tgate/a.sh\n", "gate/a.sh", "true\n"}, []string{"gate/a.sh"}},
		"a package script": {[]string{ci, job("npm run lint"), "package.json", `{"scripts": {"lint": "gate/a.sh"}}`, "gate/a.sh", "true\n"}, []string{"gate/a.sh"}},
		"a task":           {[]string{ci, job("task lint"), "Taskfile.yml", "tasks:\n  lint:\n    cmds: [gate/a.sh]\n", "gate/a.sh", "true\n"}, []string{"gate/a.sh"}},
		"a called script":  {[]string{ci, job("gate/a.sh"), "gate/a.sh", "gate/lib.sh\n", "gate/lib.sh", "true\n"}, []string{"gate/a.sh", "gate/lib.sh"}},
		"before a job":     {[]string{ci, "default:\n  before_script: [make check]\n", "Makefile", "check:\n\tgate/a.sh\n", "gate/a.sh", "true\n"}, []string{"gate/a.sh"}},
		"a variable":       {[]string{ci, "variables:\n  RUN: gate/a.sh\n", "gate/a.sh", "gate/lib.sh\n", "gate/lib.sh", "true\n"}, []string{"gate/a.sh", "gate/lib.sh"}},
	} {
		got, rows := newCIRun(nil, c.tree...)
		if !slices.Equal(got, []string{"gate/dead.sh"}) {
			t.Errorf("%s: found %v", name, got)
		}
		for _, p := range c.rows {
			if !slices.ContainsFunc(rows, func(n audit.NotChecked) bool {
				return strings.HasPrefix(n.Why, p+" is ") && strings.Contains(n.Why, ci) && !audit.NotMadeAtAll(n)
			}) {
				t.Errorf("%s: no row names %s and %s: %+v", name, p, ci, rows)
			}
		}
		if len(rows) != len(c.rows) {
			t.Errorf("%s: rows %+v", name, rows)
		}
	}
}

// TestACallOfANewGitLabCIThatIsNotFollowedIsARow: it takes no finding away and
// is no word that the check was not made. Risk: a line of the new file that
// gragas can't follow hides a script nobody calls.
func TestACallOfANewGitLabCIThatIsNotFollowedIsARow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ text, says string }{
		"a task that is not there": {job("task gone"), "calls a task that is not read"},
		"another file":             {"include: [ci/more.yml]\n", "takes jobs from another file (include)"},
		"no mapping":               {"- a\n", "cannot be read as a mapping"},
	} {
		got, rows := newCIRun(nil, ".gitlab-ci.yml", c.text)
		if !slices.Equal(got, []string{"gate/dead.sh"}) {
			t.Errorf("%s: found %v", name, got)
		}
		if len(rows) != 1 || !strings.Contains(rows[0].Why, c.says) || !strings.Contains(rows[0].Why, ".gitlab-ci.yml") || audit.NotMadeAtAll(rows[0]) {
			t.Errorf("%s: rows %+v", name, rows)
		}
	}
}

// TestAScriptAnotherFileReachesIsNoRowBesideANewGitLabCI: the other files are
// asked first, by name and by folder. Risk: the new file turns a script that is
// judged into a row.
func TestAScriptAnotherFileReachesIsNoRowBesideANewGitLabCI(t *testing.T) {
	t.Parallel()
	got, rows := newCIRun(nil, ".gitlab-ci.yml", job("gate/a.sh gate/all/b.sh"), flow, runs("gate/a.sh gate/all"), "gate/a.sh", "true\n", "gate/all/b.sh", "true\n")
	if !slices.Equal(got, []string{"gate/dead.sh"}) || len(rows) != 0 {
		t.Errorf("found %v, rows %+v", got, rows)
	}
}

// TestAnExemptScriptHasOneRowBesideANewGitLabCI. Risk: a script with its row in
// uncalled is listed twice.
func TestAnExemptScriptHasOneRowBesideANewGitLabCI(t *testing.T) {
	t.Parallel()
	got, rows := newCIRun([]model.UncalledScript{{Path: "gate/a.sh", Until: "2026-07-01"}}, ".gitlab-ci.yml", job("gate/a.sh"), "gate/a.sh", "true\n")
	if !slices.Equal(got, []string{"gate/dead.sh"}) || len(rows) != 1 || !strings.Contains(rows[0].Why, "is exempt until") {
		t.Errorf("found %v, rows %+v", got, rows)
	}
}

// TestAWordOfANewGitLabCIThatCallsNothingLeavesAFinding: a stage, a folder's
// name and a comment call no script, and a value that holds a file's whole name
// may. Risk: a new file hides a script nobody calls behind a word of its own.
func TestAWordOfANewGitLabCIThatCallsNothingLeavesAFinding(t *testing.T) {
	t.Parallel()
	const ci = ".gitlab-ci.yml"
	for name, c := range map[string]struct {
		text, script string
		row          bool
	}{
		"a stage with the folder's name":     {job("true"), "gate/dead.go", false},
		"a stage with the script's name":     {"stages: [lint]\njob:\n  stage: lint\n  script: ['true']\n", "gate/lint.js", false},
		"a comment":                          {"# gate/old.sh is gone\n" + job("true"), "gate/old.sh", false},
		"a value of a matrix":                {"job:\n  parallel:\n    matrix:\n      - RUN: gate/a.sh\n  script: [$RUN]\n", "gate/a.sh", true},
		"a file that is no mapping":          {"- gate/a.sh\n", "gate/a.sh", true},
		"a folder in one that is no mapping": {"- gate\n", "gate/dead.go", false},
	} {
		got, rows := newCIRun(nil, ci, c.text, c.script, "x\n")
		want := []string{"gate/dead.sh"}
		if !c.row {
			want = append(want, c.script)
			slices.Sort(want)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: found %v, want %v", name, got, want)
		}
		if c.row != slices.ContainsFunc(rows, func(n audit.NotChecked) bool {
			return n.Why == c.script+" is named in "+ci+" in a way that is not followed"
		}) {
			t.Errorf("%s: rows %+v", name, rows)
		}
	}
}

// TestARowOfAnotherFileStaysBesideANewGitLabCI: a script a workflow names in a
// way that is not followed keeps that row when the new file calls it. Risk: what
// was not judged is said by nobody.
func TestARowOfAnotherFileStaysBesideANewGitLabCI(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"true", "gate/lint.py"} {
		got, rows := newCIRun(nil, ".gitlab-ci.yml", job(line), flow, runs("python -c 'import lint'"), "gate/lint.py", "x\n")
		if !slices.Equal(got, []string{"gate/dead.sh"}) || len(rows) != 1 ||
			rows[0].Why != "gate/lint.py is named in "+flow+" in a way that is not followed" {
			t.Errorf("beside %q: found %v, rows %+v", line, got, rows)
		}
	}
}

// besideRun is newCIRun over a .gitlab-ci.yml that was there before the change.
func besideRun(pairs ...string) ([]string, []audit.NotChecked) {
	tree := fstest.MapFS{}
	in := audit.ScriptInput{Folders: []string{"gate"}, Src: tree, TaskFiles: []string{"Taskfile.yml"}, Tiers: []string{"full"},
		Hooks: []string{"hooks/pre-push"}, Today: "2026-06-01",
		Read: func(n string) (string, error) { b, err := fs.ReadFile(tree, n); return string(b), err }}
	for pair := range slices.Chunk(append(pairs, "gate/dead.sh", "true\n"), 2) {
		tree[pair[0]] = &fstest.MapFile{Data: []byte(pair[1])}
		in.Tracked = append(in.Tracked, pair[0])
	}
	slices.Sort(in.Tracked)
	found, rows := audit.CheckScripts(audit.RepoRules{audit.KeyScripts: "x.y.1"}, in)
	var files []string
	for _, f := range found {
		files = append(files, f.File)
	}
	return files, rows
}

// TestAGitLabCIBesideACallerIsJudgedByWhatCanBeRead: with each kind of caller
// beside it, a script the file names is a row and one nothing names is a
// finding. Risk: a script nobody calls goes in once the file is at the base.
func TestAGitLabCIBesideACallerIsJudgedByWhatCanBeRead(t *testing.T) {
	t.Parallel()
	const ci = ".gitlab-ci.yml"
	for name, caller := range map[string][]string{
		"a workflow":       {flow, runs("true")},
		"a task file":      {"Taskfile.yml", "tasks:\n  a:\n    cmds: ['true']\n"},
		"a package script": {"package.json", `{"scripts": {"a": "true"}}`},
		"a hook config":    {"lefthook.yml", "pre-push:\n  commands:\n    a:\n      run: 'true'\n"},
		"a hook file":      {".githooks/pre-push", "true\n"},
		"a named hook":     {"hooks/pre-push", "true\n"},
	} {
		got, rows := besideRun(append(caller, ci, job("gate/a.sh"), "gate/a.sh", "true\n")...)
		if !slices.Equal(got, []string{"gate/dead.sh"}) {
			t.Errorf("%s: found %v, rows %+v", name, got, rows)
		}
		if len(rows) != 1 || rows[0].Why != "gate/a.sh is called from "+ci+" alone, which is not judged" || audit.NotMadeAtAll(rows[0]) {
			t.Errorf("%s: rows %+v", name, rows)
		}
	}
}

// TestAGitLabCIWithNoCallerBesideItIsTheOneRow. Risk: a project whose only CI
// is GitLab's is told that nothing calls what its CI calls.
func TestAGitLabCIWithNoCallerBesideItIsTheOneRow(t *testing.T) {
	t.Parallel()
	for name, beside := range map[string][]string{
		"alone":                      nil,
		"a package with no scripts":  {"package.json", `{"name": "a"}`},
		"a hook's name in a subtree": {"sub/lefthook.yml", "x: y\n"},
	} {
		got, rows := besideRun(append(beside, ".gitlab-ci.yml", job("gate/a.sh"), "gate/a.sh", "true\n")...)
		if len(got) != 0 || len(rows) != 1 || rows[0].Why != "no script was judged: .gitlab-ci.yml is not read" {
			t.Errorf("%s: found %v, rows %+v", name, got, rows)
		}
	}
}

// TestAPartOfAGitLabCIThatIsNotFollowedIsSaidBesideACaller: it takes no
// finding away, and the row does not call the file new.
func TestAPartOfAGitLabCIThatIsNotFollowedIsSaidBesideACaller(t *testing.T) {
	t.Parallel()
	got, rows := besideRun(flow, runs("true"), ".gitlab-ci.yml", "include: [ci/more.yml]\n")
	if !slices.Equal(got, []string{"gate/dead.sh"}) || len(rows) != 1 ||
		!strings.HasPrefix(rows[0].Why, "a part of .gitlab-ci.yml was not followed: ") || audit.NotMadeAtAll(rows[0]) {
		t.Errorf("found %v, rows %+v", got, rows)
	}
}
