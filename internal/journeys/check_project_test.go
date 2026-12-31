package journeys

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
)

// projectBook is a book of one part, go, with one active rule that binds the
// task "gate" at rung 0.
func projectBook() map[string]string {
	return plus(bookOf(vIdentity, gateRule), map[string]string{
		"sources.jsonl": goSource,
		"tools.jsonl":   toolRows("task"),
	})
}

// goSource is the source the project book's rules stand on, and gateRule its
// rule.
const (
	goSource = `{"attribution":"The Go authors","kind":"guide","locator":"https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go","verified":"2026-11-01"}
`
	gateRule = `{"id":"go.errors.1","statement":"Hold the gate task.","strength":"must","status":"active","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"task","target":"config","entry":"gate","severity":"error","rung":0,"run_point":"push"}]}
`
)

// projectRepo is a project that pins the book beside it: a repository root,
// the pin, and a Taskfile that holds the task named by tasks.
func projectRepo(t *testing.T, tasks string) string {
	t.Helper()
	return projectRepoOf(t, projectBook(), bookPin, tasks)
}

// bookPin is the pin of the book beside the project, one JSON line.
const bookPin = `{"format":1,"rulebooks":[{"name":"example","source":"book"}],"tags":["part:go"]}` + "\n"

// followedWiring are files that hold the hook and CI lines init prints, as a
// project that added them has, so that check says none of them is missing. Its
// workflow runs the land job too, for every change, as the tier contract asks.
func followedWiring() map[string]string {
	return map[string]string{
		"lefthook.yml":             "pre-push:\n  commands:\n    gragas: {run: gragas check}\n",
		".github/workflows/ci.yml": "on:\n  pull_request:\n  merge_group:\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n      - run: task landing\n",
	}
}

// holdTiers gives the project in dir the tasks and the pre-push hook the tier
// contract asks for, keeping the task named, so that a check of it ends on no
// finding but the test's own.
func holdTiers(t *testing.T, dir, task string) {
	t.Helper()
	clean := filepath.Join(moduleRoot(), "internal", "core", "api", "testdata", "tiers", "clean")
	write(t, dir, "Taskfile.yml", read(t, clean, "Taskfile.yml")+"  "+task+": {cmds: [echo]}\n")
	hook := filepath.Join(dir, "hooks", "pre-push")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	filestest.WriteProgram(t, hook, []byte(heldHook(t)))
}

// heldHook is the pre-push hook of the tier contract's clean project with the
// set -e a check asks of a tracked script; without it each check lists a
// missing line that is none of the test's.
func heldHook(t *testing.T) string {
	t.Helper()
	text := read(t, filepath.Join(moduleRoot(), "internal", "core", "api", "testdata", "tiers", "clean"), "hooks/pre-push")
	return strings.Replace(text, "\n", "\nset -e\n", 1)
}

// projectRepoOf is projectRepo with the book and the pin given.
func projectRepoOf(t *testing.T, book map[string]string, pin, tasks string) string {
	t.Helper()
	dir := testenv.TempDir(t)
	files := map[string]string{
		".git":             "gitdir: elsewhere\n",
		".gragas/pin.json": pin,
		"go.mod":           "module example.org/project\n",
		"Taskfile.yml":     "version: '3'\ntasks:\n  " + tasks + ": {cmds: [echo]}\n",
	}
	for name, body := range book {
		files["book/"+name] = body
	}
	maps.Copy(files, followedWiring())
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, p, []byte(body))
	}
	return dir
}

// TestCheckBelowAPinJudgesTheProjectAgainstTheBook: the built binary, run in
// a project that pins a format 3 book, ends 1
// when the Taskfile lacks the task the rule binds, says so in the finding's
// words, and ends done when the task is there.
// Risk: a check that never reaches the book, or that passes an entry absent.
func TestCheckBelowAPinJudgesTheProjectAgainstTheBook(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	lacking, having := projectRepo(t, "lint"), projectRepo(t, "gate")
	holdTiers(t, lacking, "lint")
	holdTiers(t, having, "gate")
	absent := run(t, lacking, env, "check")
	if absent.code != 1 || !strings.Contains(absent.stdout, "go.errors.1") || !strings.Contains(absent.stdout, "findings") {
		t.Errorf("a Taskfile without the task: exit %d, want 1 naming the rule and the word findings\n%s%s", absent.code, absent.stdout, absent.stderr)
	}
	held := run(t, having, env, "check")
	if held.code != 0 || strings.Contains(held.stdout, "go.errors.1 (task") || !strings.Contains(held.stdout, "done") {
		t.Errorf("a Taskfile with the task: exit %d, want done and no finding for the rule\n%s%s", held.code, held.stdout, held.stderr)
	}
}

// TestCheckOfAReleaseNotFetchedIsNotReadyWithTheCIOption: the built binary, run
// in a project that pins a release the releases cache holds no copy of, with no
// package installed. With --ci it ends not ready, exit 4. Without, it exits 0,
// until a workflow of the project runs gragas check without --ci: then it is not
// ready too, and names that line. Each says that no rule was checked, names the
// pin's version line and the one line that fetches the release, and asks no
// source: this one's address has no host. Each screen is a golden at 80 columns.
//
// Risk: a check that fetches, a CI job that passes with nothing installed, or a
// check that judged nothing and reads as one that found nothing.
func TestCheckOfAReleaseNotFetchedIsNotReadyWithTheCIOption(t *testing.T) {
	t.Parallel()
	dir := projectRepo(t, "gate")
	pin := onePin(`"name":"example","source":"https://books.invalid/example.git","version":"1.0.0"`, `"part:go"`)
	filestest.WriteFile(t, filepath.Join(dir, ".gragas", "pin.json"), []byte(pin))
	lockExample(t, dir)
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	const plainFlow = ".github/workflows/nightly.yml"
	for _, c := range []struct {
		name string
		args []string
		code int
		says []string
		not  string
	}{
		{"check-ci-not-installed-80", []string{"check", "--ci"}, 4, []string{"not ready", "no rule was checked: ", "rulebook not fetched"}, "no-build-installed"},
		{"check-not-installed-80", []string{"check"}, 0, []string{"no rule was checked", "no-build-installed"}, "0 findings"},
		{"check-not-installed-plain-ci-80", []string{"check"}, 4, []string{"not ready", "no rule was checked", plainFlow + ":6", "write gragas check --ci"}, "no-build-installed"},
	} {
		if c.name == "check-not-installed-plain-ci-80" {
			filestest.WriteFile(t, filepath.Join(dir, filepath.FromSlash(plainFlow)), []byte("on: pull_request\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check\n"))
		}
		r := run(t, dir, env, c.args...)
		got := flat(r.stdout + r.stderr)
		for _, want := range append(c.says, ".gragas/pin.json:1", "gragas fetch --apply") {
			if !strings.Contains(got, want) {
				t.Errorf("%v of a release not fetched lacks %q\n%s%s", c.args, want, r.stdout, r.stderr)
			}
		}
		if r.code != c.code || strings.Contains(got, c.not) {
			t.Errorf("%v of a release not fetched: exit %d, want %d and never %q\n%s%s", c.args, r.code, c.code, c.not, r.stdout, r.stderr)
		}
		screen := fmt.Sprintf("$ gragas %s\n--- stdout\n%s--- stderr\n%s", strings.Join(c.args, " "), r.stdout, r.stderr)
		uitest.Golden(t, c.name, scrub(screen, dir))
	}
}

// TestTheProjectCheckScreensAreGoldensAtThreeWidths: the built binary below a
// pin ends on two screens a person reads, a finding and a
// clean run, each drawn at 80, 60 and 40 columns against a golden written only
// with -update by a person who reads the diff (cli.look.6). Risk: a closing
// sentence or a finding that wraps badly or drifts unseen.
func TestTheProjectCheckScreensAreGoldensAtThreeWidths(t *testing.T) {
	t.Parallel()
	for _, cols := range []string{"80", "60", "40"} {
		for _, tc := range []struct {
			name, task string
			code       int
		}{
			{"project-findings", "lint", 1},
			{"project-done", "gate", 0},
		} {
			t.Run(tc.name+"-"+cols, func(t *testing.T) {
				t.Parallel()
				env := ruleEnv(t)
				env["COLUMNS"] = cols
				book, pin := projectBook(), bookPin
				if tc.code != 0 {
					// following gates, the missing tiers are findings too: several rows
					book = plus(book, map[string]string{"tags.jsonl": vTags + `{"description":"Gates","dimension_id":"part","name":"Gates","position":4,"tag_id":"gates"}
`, "tag_relations.jsonl": vRelations + `{"related_tag_id":"language","relation":"implies","tag_id":"gates"}
`})
					pin = onePin(`"name":"example","source":"book"`, `"part:go","part:gates"`)
				}
				dir := projectRepoOf(t, book, pin, tc.task)
				if tc.code == 0 {
					holdTiers(t, dir, tc.task)
				}
				r := run(t, dir, env, "check")
				if r.code != tc.code {
					t.Errorf("%s: exit %d, want %d\n%s%s", tc.name, r.code, tc.code, r.stdout, r.stderr)
				}
				got := fmt.Sprintf("$ gragas check\n--- stdout\n%s--- stderr\n%s", r.stdout, r.stderr)
				uitest.Golden(t, tc.name+"-"+cols, scrub(got, dir))
			})
		}
	}
}

// kindsBook is projectBook with the kinds cli and library, and go.errors.1
// scoped to the part go and exempt for a library.
func kindsBook() map[string]string {
	return plus(projectBook(), map[string]string{
		"tags.jsonl": vTags + `{"description":"CLI","dimension_id":"kind","name":"CLI","position":4,"tag_id":"kind.cli"}
{"description":"Library","dimension_id":"kind","name":"Library","position":5,"tag_id":"kind.library"}
`,
		"scopes.jsonl": `{"description":"go.errors.1-scope","scope_id":"go.errors.1-scope"}
{"description":"go.errors.1-xa","scope_id":"go.errors.1-xa"}
`,
		"scope_tags.jsonl": `{"is_excluded":false,"scope_id":"go.errors.1-scope","tag_id":"go"}
{"is_excluded":false,"scope_id":"go.errors.1-xa","tag_id":"kind.library"}
`,
		rulesFile: `{"id":"go.errors.1","statement":"Hold the gate task.","strength":"must","status":"active","origin":"authored","scopes":["go.errors.1-scope"],"tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"exemptions":[{"scope":"go.errors.1-xa","reason":"It has no main package."}],"bindings":[{"tool":"task","target":"config","entry":"gate","severity":"error","rung":0,"run_point":"push"}]}
`,
	})
}

// TestTheProjectCheckOfARuleScopedByKindIsAGoldenAt80Columns: the built
// binary, below a pin that declares the kind library, lists
// go.errors.1 in the Exempt block with its kind and reason and judges no
// config for it, ending done; below a pin that declares no kinds, it leaves
// the rule undecided, ends findings, and one row names it. Each screen is a
// golden at 80 columns. Risk: a kind exemption that lifts nothing, or a pin
// with no kinds that drops the rule unseen.
func TestTheProjectCheckOfARuleScopedByKindIsAGoldenAt80Columns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, kinds string
		code        int
	}{
		{"project-kinds-exempt", `,"kind:library"`, 0},
		{"project-kinds-none", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := ruleEnv(t)
			env["COLUMNS"] = "80"
			dir := projectRepoOf(t, kindsBook(), onePin(`"name":"example","source":"book"`, `"part:go"`+tc.kinds), "lint")
			holdTiers(t, dir, "lint")
			r := run(t, dir, env, "check")
			if r.code != tc.code {
				t.Errorf("%s: exit %d, want %d\n%s%s", tc.name, r.code, tc.code, r.stdout, r.stderr)
			}
			got := fmt.Sprintf("$ gragas check\n--- stdout\n%s--- stderr\n%s", r.stdout, r.stderr)
			uitest.Golden(t, tc.name+"-80", scrub(got, dir))
		})
	}
}

// TestTheProjectCheckOfTheWiringIsAGoldenAt80Columns: the built binary below a
// pin whose pre-commit hook holds its line, whose pre-push hook cannot be read
// and whose CI runs no check says the CI line is missing, with the line to
// paste, and that the pre-push line is not known, ending findings. The
// screen is a golden at 80 columns. Risk: a skipped wiring line passes in
// silence, or the line to paste wraps out of reading.
func TestTheProjectCheckOfTheWiringIsAGoldenAt80Columns(t *testing.T) {
	t.Parallel()
	dir := projectRepo(t, "gate")
	if err := os.Remove(filepath.Join(dir, "lefthook.yml")); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		".githooks/pre-commit":     "set -e\ngragas check\n",
		".githooks/pre-push/notes": "",
		".github/workflows/ci.yml": "on:\n  pull_request:\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: task test\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, p, []byte(body))
	}
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	r := run(t, dir, env, "check")
	if r.code != 1 {
		t.Errorf("exit %d, want 1: a CI that is read and runs no check ends the run\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, want := range []string{"wiring-missing", "is missing"} {
		if !strings.Contains(flat(r.stdout), want) {
			t.Errorf("a CI that runs no check: the screen lacks %q\n%s%s", want, r.stdout, r.stderr)
		}
	}
	got := fmt.Sprintf("$ gragas check\n--- stdout\n%s--- stderr\n%s", r.stdout, r.stderr)
	uitest.Golden(t, "project-wiring-80", scrub(got, dir))
}
