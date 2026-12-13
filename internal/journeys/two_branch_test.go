package journeys

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
)

// The two-branch journeys run the built binary over a
// real git repository (tests.doubles.5): two branches off one base each change
// the rulebook through its commands, are merged as a person merges them, and
// the merge is then judged by guard staged, validate and check. Each is one
// longest path, from the base to the merged tree's verdict; a unit test of the
// gate or the guard alone holds hand-written files, never what git leaves after
// a real merge of what the commands wrote, which is what these hold.

// twoBranchRules is the promote rulebook with go.errors.3 a may, so two rules
// each go proposed to active on one promote and no trial is left open.
func twoBranchRules() string {
	return strings.Replace(promoteRules, "statement: Return an error.\n    strength: must", "statement: Return an error.\n    strength: may", 1)
}

// twoBranchRepo is the promote rulebook with two may rules and two decisions,
// keep-a and keep-b, committed on main and branched as gateBase, with the base
// ref named in the environment. A promote that cites one of the two writes
// its history line and its rule, and leaves decisions.yaml as the base holds
// it, so a merge's only conflict is history.jsonl.
func twoBranchRepo(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = stagedRepo(t)
	write(t, dir, "language/go/rules/errors.yaml", twoBranchRules())
	for _, slug := range []string{"keep-a", "keep-b"} {
		handDecisionNew(t, dir, slug)
	}
	commitAll(t, dir, env)
	withdrawApplied(t, dir, env, "0.9.0")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", "-M", "main")
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	return dir, env
}

// promoteCiting makes the promote of id citing the decision slug by hand, as
// the command wrote it (a line the gate cannot make again, so only a journey
// of git itself, which judges nothing, may hold it): the status moved on (a may to active, a must to
// trial), the decision of the slug kept (added when the book holds none of it)
// and one history line.
func promoteCiting(t *testing.T, dir string, env map[string]string, id, slug string) {
	t.Helper()
	to := "active"
	if ruleIsMust(t, dir, id) {
		to = "trial"
	}
	ruleStatus(t, dir, id, "proposed", to)
	handDecision(t, dir, slug)
	handLine(t, dir, "promote", "rule:"+id, map[string]string{"status": "proposed"}, map[string]string{"status": to}, slug,
		"gragas rule promote "+id+" --decision "+slug)
}

// twoBranches is side made from main by onSide and committed, then onMain on
// main, committed; the repository is left on main.
func twoBranches(t *testing.T, dir string, env map[string]string, onSide, onMain func()) {
	t.Helper()
	gitIn(t, dir, env, "checkout", "-q", "-b", "side")
	onSide()
	commitAll(t, dir, env)
	gitIn(t, dir, env, "checkout", "-q", "main")
	onMain()
	commitAll(t, dir, env)
}

// mergeSide merges side into main, uncommitted. A conflict in history.jsonl
// is resolved as guard staged's own hint says, by git merge-file --union of
// the three stages, and one in withdrawn.yaml by taking HEAD's list with what
// the other side added, and each file of ours is taken as main holds it; any
// other file left in conflict fails the journey.
func mergeSide(t *testing.T, dir string, env map[string]string, ours ...string) {
	t.Helper()
	mergeRev(t, dir, env, "side", ours...)
}

// mergeRev is mergeSide of rev into the branch checked out.
func mergeRev(t *testing.T, dir string, env map[string]string, rev string, ours ...string) {
	t.Helper()
	if err := gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", rev); err == nil {
		return
	}
	stages := t.TempDir()
	var paths []string
	for _, s := range []string{"2", "1", "3"} { // ours, base, theirs: merge-file's order
		p := filepath.Join(stages, s)
		filestest.WriteFile(t, p, []byte(gitIn(t, dir, env, "show", ":"+s+":history.jsonl")))
		paths = append(paths, p)
	}
	gitIn(t, dir, env, append([]string{"merge-file", "--union"}, paths...)...)
	write(t, dir, "history.jsonl", read(t, stages, "2"))
	gitIn(t, dir, env, "add", "history.jsonl")
	if strings.Contains(gitIn(t, dir, env, "diff", "--name-only", "--diff-filter=U"), "withdrawn.yaml") {
		// both sides appended to the list: HEAD's, then what the other side added
		base, mine, theirs := gitIn(t, dir, env, "show", ":1:withdrawn.yaml"), gitIn(t, dir, env, "show", ":2:withdrawn.yaml"), gitIn(t, dir, env, "show", ":3:withdrawn.yaml")
		if !strings.HasPrefix(mine, base) || !strings.HasPrefix(theirs, base) {
			t.Fatal("a side's withdrawn.yaml does not extend the merge base's")
		}
		write(t, dir, "withdrawn.yaml", mine+theirs[len(base):])
		gitIn(t, dir, env, "add", "withdrawn.yaml")
	}
	for _, name := range ours {
		gitIn(t, dir, env, "checkout", "--ours", "--", name)
		gitIn(t, dir, env, "add", name)
	}
	if left := strings.TrimSpace(gitIn(t, dir, env, "diff", "--name-only", "--diff-filter=U")); left != "" {
		t.Fatalf("the merge leaves more than history.jsonl in conflict:\n%s", left)
	}
}

// TestTwoBranchesThatEachPromoteARuleMergeAndEndDone (A38): main withdraws
// 2.0.0 and side 1.0.0, each appending to the withdrawn list the base holds;
// side merged, withdrawn.yaml taken as HEAD's with side's entry added and
// history.jsonl resolved by union as guard staged's hint says, passes guard
// staged and is committed; validate and check against the base then end done,
// its listing at 80 columns the golden, and the history holds each withdraw.
// Risk: two people who each change the rulebook by a command on their own
// branch cannot merge and keep a rulebook the gate passes, or the merge loses
// one change.
// Cheaper: none holds it; the gate's unit tests hold hand-written history, and
// only a real merge holds what git leaves of what the commands wrote.
func TestTwoBranchesThatEachPromoteARuleMergeAndEndDone(t *testing.T) {
	t.Parallel()
	dir, env := twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { withdrawApplied(t, dir, env, "1.0.0") },
		func() { withdrawApplied(t, dir, env, "2.0.0") })
	mergeSide(t, dir, env)
	allowed(t, "guard staged on the merge", staged(t, dir, env))
	commitAll(t, dir, env)

	allowed(t, "validate on the merge", run(t, dir, env, "validate"))
	env["COLUMNS"] = "80"
	r := gateCheck(t, dir, env)
	if r.code != 0 || !strings.Contains(flat(r.stdout), "0 gate findings against base") {
		t.Fatalf("check on the merge: exit %d, want done (0) with no finding\n%s%s", r.code, r.stdout, r.stderr)
	}
	uitest.Golden(t, "check-two-branches-merged-80", transcript([]string{"check"}, r))
	list := read(t, dir, "withdrawn.yaml")
	for _, rel := range []string{"0.9.0", "1.0.0", "2.0.0"} {
		if !strings.Contains(list, "release: "+rel+"\n") || !strings.Contains(read(t, dir, "history.jsonl"), `"entity":"release:`+rel+`"`) {
			t.Errorf("the merge does not hold the withdraw of %s with its line:\n%s", rel, list)
		}
	}
}

// TestOneRulePromotedOnBothBranchesIsAGateFindingNamingBothEntries (A38):
// 1.0.0 withdrawn on main and on side, the two lines kept by the union, is
// one gate finding of check that names the release and both entries. Each
// side's withdrawn list says the same, so git merges it to one entry and
// validate has nothing to say; only the history holds the change twice.
// Risk: a withdraw made on two branches is recorded twice and passes, so the
// history no longer says once what happened to the release.
// Cheaper: the gate's unit test holds the finding on hand-written lines; this
// holds that a real merge of two real withdraws reaches it.
func TestOneRulePromotedOnBothBranchesIsAGateFindingNamingBothEntries(t *testing.T) {
	t.Parallel()
	dir, env := twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { withdrawApplied(t, dir, env, "1.0.0") },
		func() { withdrawApplied(t, dir, env, "1.0.0") })
	mergeSide(t, dir, env)
	allowed(t, "guard staged on the merge", staged(t, dir, env))
	commitAll(t, dir, env)
	allowed(t, "validate on the merge", run(t, dir, env, "validate"))

	r := gateCheck(t, dir, env)
	if r.code != 1 {
		t.Fatalf("check on the merge: exit %d, want findings (1)\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, w := range []string{"lifecycle change made twice", "release:1.0.0", "withdraw entry 4 (line 4)", "withdraw entry 4 (line 5)", "status active to retired"} {
		if !strings.Contains(flat(r.stdout), w) {
			t.Errorf("the listing does not say %q:\n%s%s", w, r.stdout, r.stderr)
		}
	}
}

// appendedBoth resolves a merge where both sides appended to each named file:
// HEAD's file, then what side added since the base, as guard staged's hint
// says to take a file both sides only added to.
func appendedBoth(t *testing.T, dir string, env map[string]string, names ...string) {
	t.Helper()
	for _, name := range names {
		base, ours, theirs := gitIn(t, dir, env, "show", gateBase+":"+name), gitIn(t, dir, env, "show", "HEAD:"+name), gitIn(t, dir, env, "show", "side:"+name)
		if !strings.HasPrefix(theirs, base) || !strings.HasPrefix(ours, base) {
			t.Fatalf("a side's %s does not extend the base's", name)
		}
		write(t, dir, name, ours+theirs[len(base):])
		gitIn(t, dir, env, "add", name)
	}
}
