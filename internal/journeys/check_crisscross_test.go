package journeys

import (
	"strings"
	"testing"
)

// The criss-cross journeys: main and side each promote a rule, then each
// merges the other's commit before either sees the other's merge, as a drain
// does whenever a branch merges the drain back. The next merge of the two then
// has two merge bases, and git picks none. The gate and guard staged hold such
// a merge to its two parents.

// crissCrossed is twoBranchRepo with side's promote of go.errors.2 and
// main's of go.errors.3 each merged into the other, committed, and side then
// merged into main, uncommitted, with history.jsonl as main holds it: main's
// merge already holds every line of side's. The journey fails unless the two
// merges have two merge bases.
func crissCrossed(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { promoteCiting(t, dir, env, "go.errors.2", "keep-a") },
		func() { promoteCiting(t, dir, env, "go.errors.3", "keep-b") })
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
	_ = gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side")
	gitIn(t, dir, env, "checkout", "HEAD", "--", "history.jsonl")
	if left := strings.TrimSpace(gitIn(t, dir, env, "diff", "--name-only", "--diff-filter=U")); left != "" {
		t.Fatalf("the criss-cross merge leaves files in conflict:\n%s", left)
	}
	return dir, env
}

// TestACrissCrossMergeIsHeldToItsParents: a merge of two sides with two merge
// bases, each lifecycle value as both parents hold it and history.jsonl as
// main holds it, passes guard staged, and check against the base then ends
// done over its five commits. The same merge with go.errors.1's status made
// active by hand, a value neither parent holds, is refused by guard staged
// naming the parents, and committed is a gate finding naming the merge commit,
// the rule and its field.
// Risk: the gate refuses every criss-cross merge, so no drain can land; or it
// passes one that changes a lifecycle field no line of either side records.
// Cheaper: none holds it; only a real criss-cross makes git answer two merge
// bases.
func TestACrissCrossMergeIsHeldToItsParents(t *testing.T) {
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
	refusedNaming(t, "guard staged on the criss-cross merge with a hand edit", staged(t, dir, env), "held to its parents", "go.errors.1")
	commitAll(t, dir, env)
	r := gateCheck(t, dir, env)
	if r.code != 1 {
		t.Fatalf("check on the criss-cross merge with a hand edit: exit %d, want findings (1)\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, w := range []string{"lifecycle field changed without its entry", "rule:go.errors.1", headShort(t, dir, env)} {
		if !strings.Contains(flat(r.stdout), flat(w)) {
			t.Errorf("check on the criss-cross merge with a hand edit: the listing does not name %q:\n%s%s", w, r.stdout, r.stderr)
		}
	}
}
