package journeys

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// namesBound adds to base.errors.1 the binding the names check is judged
// under, and the row of the tool it names.
func namesBound(t *testing.T, s builtSource) {
	t.Helper()
	const (
		errs  = "core/base/rules/errors.jsonl"
		tools = "tools.jsonl"
		next  = `{"description":"iac-lint"`
		last  = `"rung":0,"run_point":"edit"}`
	)
	write(t, s.book, tools, replaced(t, read(t, s.book, tools), next,
		`{"description":"gragas","hand_written_presets":false,"tool_id":"gragas"}`+"\n"+next, 1))
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), last,
		last+`,{"tool":"gragas","target":"config","entry":"names","severity":"error","rung":0,"run_point":"push"}`, 1))
	commitAll(t, s.book, s.env)
}

// namedProject is builtProject with the names check bound, a repository of its
// own whose one commit is the base ref, and a names list made up here that
// holds the one name zorbquux.
func namedProject(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = builtProject(t, namesBound)
	list := filepath.Join(filestest.Private(t), "list.txt")
	filestest.WriteFile(t, list, []byte("zorbquux\n"))
	env["GRAGAS_NAMES_FILE"], env["GRAGAS_BASE_REF"] = list, gateBase
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	write(t, dir, "notes.md", "Notes of the project.\n")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	return dir, env
}

// TestCheckOfABuiltReleaseFindsAListedName: a release's bundle holds no names
// list, so check reads it beside the bundle, and a listed name in a tracked
// text is found and never said.
// Risk: the names check goes quiet on a built release.
func TestCheckOfABuiltReleaseFindsAListedName(t *testing.T) {
	t.Parallel()
	dir, env := namedProject(t)
	ends(t, "check with no listed name", run(t, dir, env, "check", "--fail-on", "names"), 0, "done")
	write(t, dir, "notes.md", "Notes of the project.\nAsk zorbquux about the rest.\n")
	commitAll(t, dir, env)
	r := run(t, dir, env, "check", "--fail-on", "names")
	ends(t, "check of a listed name", r, 1, "notes.md")
	if strings.Contains(r.stdout+r.stderr, "zorbquux") {
		t.Errorf("check said the listed name\n%s%s", r.stdout, r.stderr)
	}
}

// TestCheckOfABuiltReleaseSaysWhenTheNamesListIsNotThere: with the file
// GRAGAS_NAMES_FILE names missing, check of a built release leaves a row that
// says the names check did not run and why.
// Risk: a list that is not there passes in silence.
func TestCheckOfABuiltReleaseSaysWhenTheNamesListIsNotThere(t *testing.T) {
	t.Parallel()
	dir, env := namedProject(t)
	env["GRAGAS_NAMES_FILE"] = filepath.Join(filestest.Private(t), "absent.txt")
	ends(t, "check with a list that is not there", run(t, dir, env, "check"), 0, "names check did not run", "does not exist")
}
