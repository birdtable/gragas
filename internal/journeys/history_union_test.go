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

// unionLine is the first line init writes in .gitattributes.
const unionLine = "/history.jsonl merge=union\n"

// unionRepo is the promote rulebook with go.errors.1 and go.errors.3 both
// may, so each goes proposed to active on one promote, and two decisions,
// keep-a and keep-b, so a promote that cites one leaves decisions.jsonl as
// the base holds it; .gitattributes holds attrs ("" for no file). The two
// rules have go.errors.2's line between theirs, since git takes changes of
// lines side by side as one. It is committed on main and branched as
// gateBase, with the base ref named in the environment.
func unionRepo(t *testing.T, attrs string) (dir string, env map[string]string) {
	t.Helper()
	dir, env = stagedRepo(t)
	may := strings.NewReplacer(`"statement":"Wrap an error.","strength":"must"`, `"statement":"Wrap an error.","strength":"may"`,
		`"statement":"Return an error.","strength":"must"`, `"statement":"Return an error.","strength":"may"`)
	write(t, dir, rulesFile, may.Replace(promoteRules))
	for _, slug := range []string{"keep-a", "keep-b"} {
		handDecisionNew(t, dir, slug)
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

// unionPromotes writes the promote of go.errors.1 citing keep-a on a branch
// side, and go.errors.3 citing keep-b on main, by hand, each committed; the
// repository is left on main. The lines are ones the gate cannot make again,
// for no command writes a promote now: they serve a journey of git's merge,
// which judges nothing.
func unionPromotes(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	promote := func(id, slug string) {
		promoteCiting(t, dir, env, id, slug)
		commitAll(t, dir, env)
	}
	gitIn(t, dir, env, "checkout", "-q", "-b", "side")
	promote("go.errors.1", "keep-a")
	gitIn(t, dir, env, "checkout", "-q", "main")
	promote("go.errors.3", "keep-b")
}

// TestInitGivesTheHistoryGitsUnionMerge (A38): init writes .gitattributes in
// the rulebook's folder with one line that gives history.jsonl, and only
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
	// the lines after it keep the records' line ends
	if got := read(t, dir, ".gitattributes"); !strings.HasPrefix(got, unionLine) || strings.Count(got, "merge=") != 1 {
		t.Fatalf(".gitattributes = %q, want %q first and no other merge line", got, unionLine)
	}
	for path, want := range map[string]string{"history.jsonl": "union", "rulebook.json": "unspecified", "rules/history.jsonl": "unspecified"} {
		if got := strings.TrimSpace(gitIn(t, dir, env, "check-attr", "merge", "--", path)); got != path+": merge: "+want {
			t.Errorf("git check-attr merge %s = %q, want merge %s", path, got, want)
		}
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
