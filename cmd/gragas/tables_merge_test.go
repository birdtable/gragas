package main

import (
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// mergeBook is tablesProject with five rules, so that the first and the last
// stand far enough apart for git to merge a change of each, a decision keep to
// promote on, and the base committed. The answers run gragas, wanting exit 0,
// and git.
func mergeBook(t *testing.T) (dir string, run func(...string) (int, string), does func(...string), git func(...string)) {
	t.Helper()
	_, dir, run, commit := tablesProject(t)
	does = func(args ...string) {
		t.Helper()
		if code, said := run(args...); code != 0 {
			t.Fatalf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
	git = func(args ...string) {
		t.Helper()
		configtest.MustGit(t, dir, nil, args...)
	}
	for _, says := range []string{"Name it.", "Keep it short.", "Read it twice.", "Date it."} {
		does("rule", "new", "--concern", "base.general", "--statement", says, "--strength", "may", "--apply")
	}
	does("source", "new", "--slug", "effective-go", "--source-kind", "guide", "--title", "Effective Go", "--locator", "https://go.dev/doc/effective_go", "--apply")
	does("rule", "edit", "base.general.5", "--source", "effective-go", "--apply")
	writeIn(t, dir, "decisions.jsonl", `{"decision_id":"keep","title":"Keep it","text":"It is of use.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"me","decided_on":"2026-10-20"}`+"\n")
	does("validate", "--apply")
	commit()
	git("branch", "-M", "main")
	return dir, run, does, git
}

// twoSides makes side of main by onSide and then main's own commit by onMain,
// and leaves main checked out.
func twoSides(t *testing.T, dir string, git func(...string), onSide, onMain func()) {
	t.Helper()
	git("checkout", "-q", "-b", "side")
	onSide()
	commitHead(t, dir)
	git("checkout", "-q", "main")
	onMain()
	commitHead(t, dir)
}

// conflicted merges side, which must stop on the files named and no other, and
// gives history.jsonl, which the union holds, no hand step.
func conflicted(t *testing.T, dir string, files ...string) {
	t.Helper()
	if _, _, code, err := configtest.GitRun(t, dir, nil, "merge", "-q", "--no-ff", "--no-commit", "side"); err != nil || code == 0 {
		t.Fatalf("git merge side: exit %d, %v; want a conflict in %v", code, err, files)
	}
	left := strings.Fields(string(configtest.MustGit(t, dir, nil, "diff", "--name-only", "--diff-filter=U")))
	if !slices.Equal(left, files) {
		t.Fatalf("the merge leaves %v in conflict, want %v", left, files)
	}
}

// green is validate and check both ending done.
func green(t *testing.T, what string, run func(...string) (int, string)) {
	t.Helper()
	for _, command := range []string{"validate", "check"} {
		if code, said := run(command); code != 0 {
			t.Errorf("gragas %s %s: exit %d\n%s", command, what, code, said)
		}
	}
}

// TestTwoBranchesThatEachChangeARuleMergeWithNoHandStep: side changes the first
// rule by its command and main the last; git merges the two with no conflict,
// history.jsonl holding both entries by the union init sets, and validate and
// check end done with no notice of the union.
// Risk: every two branches that each change a rule conflict on the history, or
// the union leaves a chain that check refuses.
func TestTwoBranchesThatEachChangeARuleMergeWithNoHandStep(t *testing.T) {
	t.Parallel()
	dir, run, does, git := mergeBook(t)
	twoSides(t, dir, git,
		func() { does("rule", "edit", "base.general.1", "--statement", "Say why, and when.", "--apply") },
		func() { does("rule", "promote", "base.general.5", "--decision", "keep", "--apply") })
	git("merge", "-q", "--no-ff", "-m", "merge", "side")
	history := readIn(t, dir, "history.jsonl")
	for _, one := range []string{`"kind":"edit"`, `"kind":"promote"`} {
		if !strings.Contains(history, one) {
			t.Errorf("the merged history does not hold %s:\n%s", one, history)
		}
	}
	green(t, "on the merge", run)
	if _, said := run("check"); strings.Contains(said, "merge=union") {
		t.Errorf("check says a notice of the union that is set:\n%s", said)
	}
}

// TestOneRuleMovedTwoWaysOnTwoBranchesIsAFindingWithAWayThrough: side promotes
// a rule and main retires it. The merge that keeps main's line and both entries
// is one finding of check that names the rule and both moves; with main's
// commit dropped, side merged and the retire made again on it, validate and
// check end done.
// Risk: two people who move one rule two ways merge a rulebook check passes,
// holding whichever status git kept, or have no way to one it passes.
func TestOneRuleMovedTwoWaysOnTwoBranchesIsAFindingWithAWayThrough(t *testing.T) {
	t.Parallel()
	dir, run, does, git := mergeBook(t)
	retire := func() { does("rule", "retire", "base.general.5", "--apply") }
	twoSides(t, dir, git, func() { does("rule", "promote", "base.general.5", "--decision", "keep", "--apply") }, retire)
	conflicted(t, dir, ruleRows)
	git("checkout", "--ours", "--", ruleRows)
	commitHead(t, dir)
	code, said := run("check")
	if code != 1 || strings.Count(said, "lifecycle field moved two ways") != 1 {
		t.Errorf("gragas check on the merge: exit %d, want the one finding of the two moves\n%s", code, said)
	}
	for _, want := range []string{"rule:base.general.5", "makes status proposed to retired", "makes status proposed to active", "drop one side's commit"} {
		if !strings.Contains(said, want) {
			t.Errorf("the finding does not say %q:\n%s", want, said)
		}
	}

	git("reset", "-q", "--hard", "HEAD~2")
	git("merge", "-q", "side")
	retire()
	commitHead(t, dir)
	green(t, "after the way through", run)
}

// TestAnIDBothBranchesTookIsSettledByMakingOneAgain: main and side each add a
// rule and each is given one id. The merge that keeps both lines does not
// load, and names the second's line; with side merged first and main's rule made again
// on it, the rule takes the next id and validate and check end done.
// Risk: two rules under one id load as one, or two people who each add a rule
// cannot reach a rulebook check passes.
func TestAnIDBothBranchesTookIsSettledByMakingOneAgain(t *testing.T) {
	t.Parallel()
	dir, run, does, git := mergeBook(t)
	adds := func(says string) func() {
		return func() {
			does("rule", "new", "--concern", "base.general", "--statement", says, "--strength", "may", "--apply")
		}
	}
	twoSides(t, dir, git, adds("Say who."), adds("Say where."))
	base, theirs := string(configtest.MustGit(t, dir, nil, "show", "base:"+ruleRows)), string(configtest.MustGit(t, dir, nil, "show", "side:"+ruleRows))
	conflicted(t, dir, ruleRows)
	git("checkout", "--ours", "--", ruleRows)
	appendIn(t, dir, ruleRows, strings.TrimPrefix(theirs, base))
	commitHead(t, dir)
	for _, command := range []string{"validate", "check"} {
		if code, said := run(command); code != 1 || !strings.Contains(said, ruleRows) || !strings.Contains(said, "line 7 was not loaded, since a key") {
			t.Errorf("gragas %s over two rules of one id: exit %d, want the finding that names the second's line\n%s", command, code, said)
		}
	}

	git("reset", "-q", "--hard", "HEAD~2")
	git("merge", "-q", "side")
	adds("Say where.")()
	commitHead(t, dir)
	green(t, "after the way through", run)
	if rules := readIn(t, dir, "rules.jsonl"); !strings.Contains(rules, `"base.general.7"`) {
		t.Errorf("the rule made again has no id of its own:\n%s", rules)
	}
}

// TestCheckOverTwoMergeBasesIsNotReadyUntilTheBaseIsMerged: main and side each
// change a rule and each merges the other's commit, so the two have two merge
// bases. check on side against main ends not ready and says so, with no
// verdict; with main merged into side, and the history as main holds it, which
// has every line of side's in another order, it ends done.
// Risk: check holds the change to one of the two bases, picked by git, and
// passes or refuses by the pick.
func TestCheckOverTwoMergeBasesIsNotReadyUntilTheBaseIsMerged(t *testing.T) {
	t.Parallel()
	dir, run, does, git := mergeBook(t)
	twoSides(t, dir, git,
		func() { does("rule", "edit", "base.general.1", "--statement", "Say why, and when.", "--apply") },
		func() { does("rule", "promote", "base.general.5", "--decision", "keep", "--apply") })
	git("branch", "was")
	git("merge", "-q", "--no-ff", "-m", "side into main", "side")
	git("checkout", "-q", "side")
	git("merge", "-q", "--no-ff", "-m", "main into side", "was")
	if bases := strings.Fields(string(configtest.MustGit(t, dir, nil, "merge-base", "--all", "main", "side"))); len(bases) != 2 {
		t.Fatalf("main and side have the merge bases %v, want two", bases)
	}
	git("branch", "-f", "base", "main")
	code, said := run("check")
	if code != 4 || !strings.Contains(said, "no one merge base") || !strings.Contains(said, "2 merge bases, and none is picked") {
		t.Errorf("gragas check over two merge bases: exit %d, want not ready (4) saying so\n%s", code, said)
	}
	git("merge", "-q", "--no-ff", "--no-commit", "main")
	git("checkout", "main", "--", "history.jsonl")
	commitHead(t, dir)
	green(t, "with the base merged", run)
}
