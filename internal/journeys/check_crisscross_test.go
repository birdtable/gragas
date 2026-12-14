package journeys

import (
	"strings"
	"testing"
)

// The criss-cross journeys: main and side each withdraw a release, then each
// merges the other's commit before either sees the other's merge, as a drain
// does whenever a branch merges the drain back. The next merge of the two then
// has two merge bases, and git picks none. The gate and guard staged hold such
// a merge to every merge base git names, and pass it only where each passes
// it; a merge of sides with no commit in common has none, and is refused.

// crossed is twoBranchRepo with side's withdraw of 1.0.0 and main's of
// 2.0.0 each merged into the other, committed; the repository is left
// on main. The journey fails unless main and side then have two merge bases.
func crossed(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { withdrawApplied(t, dir, env, "1.0.0") },
		func() { withdrawApplied(t, dir, env, "2.0.0") })
	onMain := strings.TrimSpace(gitIn(t, dir, env, "rev-parse", "main"))
	mergeSide(t, dir, env)
	commitAll(t, dir, env)
	gitIn(t, dir, env, "checkout", "-q", "side")
	mergeRev(t, dir, env, onMain)
	commitAll(t, dir, env)
	gitIn(t, dir, env, "checkout", "-q", "main")
	if bases := strings.Fields(gitIn(t, dir, env, "merge-base", "--all", "main", "side")); len(bases) != 2 {
		t.Fatalf("main and side have %d merge bases, want 2: the journey planted no criss-cross\n%v", len(bases), bases)
	}
	return dir, env
}

// crissCrossed is crossed with side then merged into main, uncommitted, with
// history.jsonl as main holds it: main's merge already holds every line of
// side's, in another order.
func crissCrossed(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = crossed(t)
	mergeCrossed(t, dir, env)
	return dir, env
}

// mergeCrossed merges side into main, uncommitted, with history.jsonl as
// main holds it; any file left in conflict fails the journey.
func mergeCrossed(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	_ = gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side")
	gitIn(t, dir, env, "checkout", "HEAD", "--", "history.jsonl", "withdrawn.yaml")
	if left := strings.TrimSpace(gitIn(t, dir, env, "diff", "--name-only", "--diff-filter=U")); left != "" {
		t.Fatalf("the criss-cross merge leaves files in conflict:\n%s", left)
	}
}

// gateFinds runs check and fails the journey unless it ends with findings
// (1) and the listing names each of words.
func gateFinds(t *testing.T, what, dir string, env map[string]string, words ...string) {
	t.Helper()
	r := gateCheck(t, dir, env)
	if r.code != 1 {
		t.Fatalf("check on %s: exit %d, want findings (1)\n%s%s", what, r.code, r.stdout, r.stderr)
	}
	for _, w := range words {
		if !strings.Contains(flat(r.stdout), flat(w)) {
			t.Errorf("check on %s: the listing does not name %q:\n%s%s", what, w, r.stdout, r.stderr)
		}
	}
}

// TestACrissCrossMergeIsHeldToEachMergeBase: a merge of two sides with two
// merge bases, each lifecycle value as both sides hold it and history.jsonl
// as main holds it, passes guard staged, and check against the base then ends
// done over its five commits. The same merge with go.errors.1's status made
// active by hand, a value neither side's history records, is refused by guard
// staged naming the two merge bases, and committed is a gate finding naming
// the merge commit, the rule and its field.
// Risk: the gate refuses every criss-cross merge, so no drain can land; or it
// passes one that changes a lifecycle field no line of either side records.
// Cheaper: none holds it; only a real criss-cross makes git answer two merge
// bases.
func TestACrissCrossMergeIsHeldToEachMergeBase(t *testing.T) {
	t.Parallel()
	dir, env := crissCrossed(t)
	allowed(t, "guard staged on the criss-cross merge", staged(t, dir, env))
	commitAll(t, dir, env)
	if r := gateCheck(t, dir, env); r.code != 0 || !strings.Contains(flat(r.stdout), "0 gate findings against base, 5 commits") {
		t.Fatalf("check on the criss-cross merge: exit %d, want done (0) with no finding over 5 commits\n%s%s", r.code, r.stdout, r.stderr)
	}

	dir, env = crissCrossed(t)
	edit(t, dir, "language/go/rules/errors.yaml", "statement: Wrap an error.\n    strength: must\n    status: proposed", "statement: Wrap an error.\n    strength: must\n    status: active")
	gitIn(t, dir, env, "add", "-A")
	refusedNaming(t, "guard staged on the criss-cross merge with a hand edit", staged(t, dir, env), "2 merge bases", "held to each", "go.errors.1")
	commitAll(t, dir, env)
	gateFinds(t, "the criss-cross merge with a hand edit", dir, env, "lifecycle field changed without its entry", "rule:go.errors.1", headShort(t, dir, env))
}

// TestAMergeOfUnrelatedHistoriesIsRefused: a branch with no commit in common
// with main, holding no rulebook, merged into main with
// --allow-unrelated-histories, has no merge base: guard staged refuses it
// naming that, and committed it is a gate finding naming the merge commit.
// Risk: a merge with no merge base is passed with nothing to hold its
// lifecycle fields to. Cheaper: none holds it; only a real git with
// unrelated histories answers no merge base.
func TestAMergeOfUnrelatedHistoriesIsRefused(t *testing.T) {
	t.Parallel()
	dir, env := twoBranchRepo(t)
	gitIn(t, dir, env, "checkout", "-q", "--orphan", "lone")
	gitIn(t, dir, env, "read-tree", "--empty")
	write(t, dir, "lone.txt", "a history of its own\n")
	gitIn(t, dir, env, "add", "lone.txt")
	gitIn(t, dir, env, "commit", "-q", "-m", "lone")
	gitIn(t, dir, env, "checkout", "-q", "-f", "main")
	if err := gitTry(t, dir, env, "merge-base", "main", "lone"); err == nil {
		t.Fatal("main and lone have a merge base: the journey planted no unrelated history")
	}
	gitIn(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "--allow-unrelated-histories", "lone")
	refusedNaming(t, "guard staged on a merge of unrelated histories", staged(t, dir, env), "no commit in common")
	commitAll(t, dir, env)
	gateFinds(t, "a merge of unrelated histories", dir, env, "no commit in common", headShort(t, dir, env))
}
