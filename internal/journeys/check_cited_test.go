package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
)

const citedKind = "cited-rule-missing"

// Risk: a text that cites a rule nobody has, and check saying nothing; or a
// real id, a fenced one, or a link's target listed as if it were one.
func TestCheckListsACitedRuleThatIsNotThere(t *testing.T) {
	t.Parallel()
	dir, env := releasedBook(t)
	write(t, dir, "quiet.md", "Real `go.errors.1`, bare go.errors.99, an unknown `go.nothing.3`, `go.errors.99()`.\n"+
		"```\n`go.errors.98`\n```\n")
	write(t, dir, "loud.md", "First line.\nSee `go.errors.99` and ``go.errors.97``.\n")
	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("`go.errors.96`\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, outside, filepath.Join(dir, "linked.md"))
	commitAll(t, dir, env)

	r := run(t, dir, env, "check", "--json")
	for _, want := range []string{citedKind, "loud.md:2", "go.errors.99", "go.errors.97"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("exit %d, no %q in\n%s%s", r.code, want, r.stdout, r.stderr)
		}
	}
	for _, not := range []string{"go.errors.98", "go.errors.96", "go.nothing.3", "quiet.md", "linked.md:"} {
		if strings.Contains(r.stdout, not) {
			t.Errorf("%q is listed:\n%s", not, r.stdout)
		}
	}
	if r.code != 0 {
		t.Errorf("a finding not named by --fail-on: exit %d, want 0", r.code)
	}
	ends(t, "--fail-on", run(t, dir, env, "check", "--fail-on", citedKind), 1, citedKind)
}

// Risk: a retired or renumbered rule's id listed as missing, or every id of a
// rulebook listed when its ids could not be read.
func TestCheckKnowsEveryIDARulebookHasIssued(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	env := ruleEnv(t)
	shortFolders(t, env)
	for _, statement := range []string{"Return errors, do not panic.", "Wrap errors with what was being done."} {
		if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", statement, "--apply"); r.code != 0 {
			t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	if r := ruleRun(t, dir, "retire", "go.errors.2", "--apply"); r.code != 0 {
		t.Fatalf("rule retire: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	put(t, dir, map[string]string{"docs/notes.md": "Kept `go.errors.1`, retired `go.errors.2`, never `go.errors.99`.\n"})
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase

	r := run(t, dir, env, "check", "--json")
	if !strings.Contains(r.stdout, "go.errors.99") || strings.Contains(r.stdout, "go.errors.2 is cited") {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}

	const rules = "core/go/rules/errors.jsonl"
	write(t, dir, rules, "not a row\n")
	commitAll(t, dir, env)
	r = run(t, dir, env, "check", "--json")
	if strings.Contains(r.stdout, "is cited") || !strings.Contains(r.stdout, rules) {
		t.Errorf("rules that cannot be read: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// Risk: a check below a pin that never looks, or that lists what a project
// below it cites, which is that project's own to check.
func TestCheckBelowAPinListsACitedRuleThatIsNotThere(t *testing.T) {
	t.Parallel()
	dir, env := projectRepo(t, "gate"), ruleEnv(t)
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub", ".gragas"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "loud.md", "See `go.errors.99`.\n")
	write(t, dir, "sub/.gragas/pin.json", bookPin)
	write(t, dir, "sub/inner.md", "See `go.errors.97`.\n")
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)

	r := run(t, dir, env, "check", "--json")
	if r.code != 0 || !strings.Contains(r.stdout, citedKind) || !strings.Contains(r.stdout, "go.errors.99") || strings.Contains(r.stdout, "go.errors.97") {
		t.Errorf("exit %d, want 0 listing go.errors.99 and not go.errors.97\n%s%s", r.code, r.stdout, r.stderr)
	}
	ends(t, "--fail-on", run(t, dir, env, "check", "--fail-on", citedKind), 1, citedKind)
}
