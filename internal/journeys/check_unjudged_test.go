package journeys

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// TestCheckIsNotReadyOverAMustRuleItsScriptCheckCouldNotMake: a must rule on
// uncalled scripts, in a project that names no folder to look in, ends check
// not ready. Under a should rule the same project ends done. Risk: a rule
// nothing judged reads as one that holds.
func TestCheckIsNotReadyOverAMustRuleItsScriptCheckCouldNotMake(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		strength string
		code     int
		says     string
	}{
		{"must", 4, "check_folders"},
		{"should", 0, "done"},
	} {
		env := ruleEnv(t)
		book := projectBook()
		book[rulesFile] += `{"id":"go.errors.2","statement":"Call every script.","strength":"` + c.strength + `","status":"active","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"gragas","target":"config","entry":"uncalled-scripts","severity":"error","rung":0,"run_point":"push"}]}` + "\n"
		book["tools.jsonl"] = toolRows("gragas", "task")
		dir := projectRepoOf(t, book, bookPin, "gate")
		holdTiers(t, dir, "gate")
		if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, env, "init", "-q")
		gittest.SetConfig(t, dir, "gc.auto", "0")
		gittest.SetConfig(t, dir, "maintenance.auto", "false")
		commitAll(t, dir, env)
		ends(t, "check under a "+c.strength+" rule", run(t, dir, env, "check"), c.code, c.says)
	}
}

// TestCheckIsNotReadyBeforeThePackagesAreInstalled: a CI job that runs check
// before it installs the project's packages finds no installed build of the
// release, so a must rule of a tool that reads its release from one is not
// judged and check ends not ready. Risk: a job that ran nothing ends green.
func TestCheckIsNotReadyBeforeThePackagesAreInstalled(t *testing.T) {
	t.Parallel()
	dir, env := builtProject(t, standinReadsItsBuild)
	ends(t, "check with nothing installed", run(t, dir, env, "check"), 4,
		"install the project's packages", "not judged: base.errors.1")
}

// standinReadsItsBuild binds base.errors.1 to the standin beside its task
// binding, and has the release ship the standin as a plugin that builds nothing
// and names where the installed build of a release lies. gragas release ships no
// plugin that writes no preset, and init takes a release that holds one, so its
// files are added to the folder. It is approved in a copy of the book: a book
// that locks such a plugin is not released.
func standinReadsItsBuild(t *testing.T, s builtSource) {
	t.Helper()
	const (
		errs  = "core/base/rules/errors.jsonl"
		tools = "tools.jsonl"
		task  = `{"description":"task"`
		bound = `{"tool":"task","target":"config","entry":"gate"`
		does  = `"provides": ["entries"], "delivery": "none", "extends": false, "warning": false, "code_configs": [], "config": {"files": ["standin.conf"]}, "locate": {"manifest": "rulebook.json", "name": "/name", "version": "/version"}, "resolve_from": "node_modules"`
	)
	write(t, s.book, tools, replaced(t, read(t, s.book, tools), task,
		`{"description":"standin","hand_written_presets":false,"tool_id":"standin"}`+"\n"+task, 1))
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), bound,
		`{"tool":"standin","target":"source","entry":"errcheck","severity":"error","rung":2,"run_point":"push"},`+bound, 1))
	commitAll(t, s.book, s.env)
	apart := testenv.TempDir(t)
	copyTree(t, s.book, apart)
	standinApproved(t, apart, s.env, does)
	for name, body := range standinFiles(t, does) {
		s.added["plugins/standin/1.0.0/"+name] = body
	}
}
