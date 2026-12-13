package journeys

import (
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// The history union journeys (A38) run the built binary over a real git
// repository: init gives history.jsonl git's union merge in the rulebook's
// .gitattributes, and with it two branches that each append entries merge
// with no hand step, which is what A38's "git merges history.jsonl by
// concatenation" rests on.

// unionLine is the line init writes in .gitattributes.
const unionLine = "/history.jsonl merge=union\n"

// unionRepo is the promote rulebook with go.errors.2 and go.errors.3 both
// may, so each goes proposed to active on one promote, and two decisions,
// keep-a and keep-b, so a promote that cites one leaves decisions.yaml as
// the base holds it; .gitattributes holds attrs ("" for no file). It is
// committed on main and branched as gateBase, with the base ref named in the
// environment.
func unionRepo(t *testing.T, attrs string) (dir string, env map[string]string) {
	t.Helper()
	dir, env = stagedRepo(t)
	write(t, dir, "language/go/rules/errors.yaml", strings.Replace(promoteRules, "statement: Return an error.\n    strength: must", "statement: Return an error.\n    strength: may", 1))
	for _, slug := range []string{"keep-a", "keep-b"} {
		if r := run(t, dir, env, "decision", "new", "--decision-slug", slug, "--title", "Keep "+slug, "--text", "Let it run a release.",
			"--rejected", "wait: slower", "--apply"); r.code != 0 {
			t.Fatalf("decision new %s: exit %d\n%s%s", slug, r.code, r.stdout, r.stderr)
		}
	}
	if attrs != "" {
		write(t, dir, ".gitattributes", attrs)
	}
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", "-M", "main")
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	return dir, env
}

// unionPromotes promotes go.errors.2 citing keep-a on a branch side, and
// go.errors.3 citing keep-b on main, each committed; the repository is left
// on main.
func unionPromotes(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	promote := func(id, slug string) {
		if r := run(t, dir, env, "rule", "promote", id, "--decision", slug, "--apply"); r.code != 0 {
			t.Fatalf("rule promote %s --decision %s: exit %d\n%s%s", id, slug, r.code, r.stdout, r.stderr)
		}
		commitAll(t, dir, env)
	}
	gitIn(t, dir, env, "checkout", "-q", "-b", "side")
	promote("go.errors.2", "keep-a")
	gitIn(t, dir, env, "checkout", "-q", "main")
	promote("go.errors.3", "keep-b")
}

// TestInitGivesTheHistoryGitsUnionMerge (A38): init writes .gitattributes in
// the rulebook's folder with the one line that gives history.jsonl, and only
// it, git's union merge, and git reads it so.
// Risk: init writes no line, or one git reads otherwise, and every two
// branches that each change a rule conflict on history.jsonl.
// Cheaper: the unit test holds the bytes; only git says what they mean to it.
func TestInitGivesTheHistoryGitsUnionMerge(t *testing.T) {
	t.Parallel()
	dir, env := newFolder(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	if r := run(t, dir, env, "init", "--kind", "rulebook", "--name", "demo", "--owner", "team-a", "--apply"); r.code != 0 {
		t.Fatalf("init: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if got := read(t, dir, ".gitattributes"); got != unionLine {
		t.Fatalf(".gitattributes = %q, want %q", got, unionLine)
	}
	for path, want := range map[string]string{"history.jsonl": "union", "rulebook.yaml": "unspecified", "rules/history.jsonl": "unspecified"} {
		if got := strings.TrimSpace(gitIn(t, dir, env, "check-attr", "merge", "--", path)); got != path+": merge: "+want {
			t.Errorf("git check-attr merge %s = %q, want merge %s", path, got, want)
		}
	}
}

// TestTwoBranchesThatEachPromoteMergeByTheUnionWithNoHandStep (A38): with
// init's line, main's promote of go.errors.3 and side's of go.errors.2 merge
// with no conflict, history.jsonl holding both sides' lines; guard staged
// passes the merge, and validate and check against the base end done, with
// no notice of the union.
// Risk: the attribute is written but git still conflicts, or the union drops
// or reorders an entry so the gate refuses the merged chain.
// Cheaper: none holds it; only a real merge holds what git's union leaves of
// what the commands wrote.
func TestTwoBranchesThatEachPromoteMergeByTheUnionWithNoHandStep(t *testing.T) {
	t.Parallel()
	dir, env := unionRepo(t, unionLine)
	unionPromotes(t, dir, env)
	if err := gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side"); err != nil {
		t.Fatalf("the merge stopped, want no conflict: %v\n%s", err, gitIn(t, dir, env, "status", "--short"))
	}
	hist := read(t, dir, "history.jsonl")
	for _, id := range []string{"go.errors.2", "go.errors.3"} {
		if strings.Count(hist, `"entity":"rule:`+id+`"`) != 1 {
			t.Errorf("the merged history holds %s's promote %d times, want once:\n%s", id, strings.Count(hist, `"entity":"rule:`+id+`"`), hist)
		}
	}
	allowed(t, "guard staged on the merge", staged(t, dir, env))
	commitAll(t, dir, env)
	allowed(t, "validate on the merge", run(t, dir, env, "validate"))
	r := gateCheck(t, dir, env)
	if out := flat(r.stdout); r.code != 0 || !strings.Contains(out, "0 gate findings against base") || strings.Contains(out, "merge=union") {
		t.Fatalf("check on the merge: exit %d, want done (0) with no finding and no union notice\n%s%s", r.code, r.stdout, r.stderr)
	}
	if rules := read(t, dir, "language/go/rules/errors.yaml"); strings.Count(rules, "status: active") != 2 {
		t.Errorf("the merged rules do not hold both promotes:\n%s", rules)
	}
}

// TestWithoutTheLineTheMergeConflictsAndCheckNamesIt (A38): the same two
// promotes over a book with no .gitattributes conflict on history.jsonl,
// which is what the line takes away, and check on the base names the line
// and the file in a notice, still ending done.
// Risk: a rulebook made before init wrote the line is never told why its
// merges conflict.
// Cheaper: the unit test holds the notice; this holds that git conflicts
// without the line, so the line is what the merge rests on.
func TestWithoutTheLineTheMergeConflictsAndCheckNamesIt(t *testing.T) {
	t.Parallel()
	dir, env := unionRepo(t, "")
	r := gateCheck(t, dir, env)
	if out := flat(r.stdout); r.code != 0 || !strings.Contains(out, "add the line /history.jsonl merge=union to .gitattributes") {
		t.Fatalf("check with no .gitattributes: exit %d, want done (0) with the union notice\n%s%s", r.code, r.stdout, r.stderr)
	}
	unionPromotes(t, dir, env)
	if err := gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side"); err == nil {
		t.Fatal("the merge went through with no .gitattributes: the line is not what it rests on")
	}
	if left := strings.TrimSpace(gitIn(t, dir, env, "diff", "--name-only", "--diff-filter=U")); left != "history.jsonl" {
		t.Errorf("in conflict: %q, want history.jsonl", left)
	}
}
