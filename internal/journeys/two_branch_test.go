package journeys

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The two-branch journeys (M2-17) run the built binary over a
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
		if r := run(t, dir, env, "decision", "new", "--decision-slug", slug, "--title", "Keep "+slug, "--text", "Let it run a release.",
			"--rejected", "wait: slower", "--apply"); r.code != 0 {
			t.Fatalf("decision new %s: exit %d\n%s%s", slug, r.code, r.stdout, r.stderr)
		}
	}
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", "-M", "main")
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	return dir, env
}

// promoteCiting runs rule promote id citing the decision slug, applied.
func promoteCiting(t *testing.T, dir string, env map[string]string, id, slug string) {
	t.Helper()
	if r := run(t, dir, env, "rule", "promote", id, "--decision", slug, "--apply"); r.code != 0 {
		t.Fatalf("rule promote %s --decision %s: exit %d\n%s%s", id, slug, r.code, r.stdout, r.stderr)
	}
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
// the three stages, and each file of ours is taken as main holds it; any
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
	for _, name := range ours {
		gitIn(t, dir, env, "checkout", "--ours", "--", name)
		gitIn(t, dir, env, "add", name)
	}
	if left := strings.TrimSpace(gitIn(t, dir, env, "diff", "--name-only", "--diff-filter=U")); left != "" {
		t.Fatalf("the merge leaves more than history.jsonl in conflict:\n%s", left)
	}
}

// TestTwoBranchesThatEachPromoteARuleMergeAndEndDone (A38): main promotes
// go.errors.3 and side go.errors.2, each citing a decision of the base; side
// merged, history.jsonl resolved by union as guard staged's hint says, passes
// guard staged and is committed; validate and check against the base then end
// done, its listing at 80 columns the golden, and history lists each rule's
// promote.
// Risk: two people who each promote a rule on their own branch cannot merge
// and keep a rulebook the gate passes, or the merge loses one promote.
// Cheaper: none holds it; the gate's unit tests hold hand-written history, and
// only a real merge holds what git leaves of what the commands wrote.
func TestTwoBranchesThatEachPromoteARuleMergeAndEndDone(t *testing.T) {
	t.Parallel()
	dir, env := twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { promoteCiting(t, dir, env, "go.errors.2", "keep-a") },
		func() { promoteCiting(t, dir, env, "go.errors.3", "keep-b") })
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
	rules := read(t, dir, "language/go/rules/errors.yaml")
	if strings.Count(rules, "status: active") != 2 {
		t.Errorf("the merged rules do not hold both promotes:\n%s", rules)
	}
	for _, id := range []string{"go.errors.2", "go.errors.3"} {
		if h := run(t, dir, env, "history", id); h.code != 0 || !strings.Contains(h.stdout, "promote") {
			t.Errorf("history %s: exit %d, want its promote listed\n%s%s", id, h.code, h.stdout, h.stderr)
		}
	}
}

// TestOneRulePromotedOnBothBranchesIsAGateFindingNamingBothEntries (A38):
// go.errors.2 promoted on main citing keep-b and on side citing keep-a, the
// two lines kept by the union, is one gate finding of check that names the
// rule and both entries. Each side's rule file says active, so git merges it
// to one line and validate has nothing to say; only the history holds the
// change twice.
// Risk: a promote made on two branches is recorded twice and passes, so the
// history no longer says once what happened to the rule.
// Cheaper: the gate's unit test holds the finding on hand-written lines; this
// holds that a real merge of two real promotes reaches it.
func TestOneRulePromotedOnBothBranchesIsAGateFindingNamingBothEntries(t *testing.T) {
	t.Parallel()
	dir, env := twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { promoteCiting(t, dir, env, "go.errors.2", "keep-a") },
		func() { promoteCiting(t, dir, env, "go.errors.2", "keep-b") })
	mergeSide(t, dir, env)
	allowed(t, "guard staged on the merge", staged(t, dir, env))
	commitAll(t, dir, env)
	allowed(t, "validate on the merge", run(t, dir, env, "validate"))

	r := gateCheck(t, dir, env)
	if r.code != 1 {
		t.Fatalf("check on the merge: exit %d, want findings (1)\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, w := range []string{"lifecycle change made twice", "rule:go.errors.2", "entry 3 (line 3)", "entry 3 (line 4)", "status proposed to active"} {
		if !strings.Contains(flat(r.stdout), w) {
			t.Errorf("the listing does not say %q:\n%s%s", w, r.stdout, r.stderr)
		}
	}
}

// retireCiting runs rule retire id citing the decision slug, applied.
func retireCiting(t *testing.T, dir string, env map[string]string, id, slug string) {
	t.Helper()
	if r := run(t, dir, env, "rule", "retire", id, "--decision", slug, "--apply"); r.code != 0 {
		t.Fatalf("rule retire %s --decision %s: exit %d\n%s%s", id, slug, r.code, r.stdout, r.stderr)
	}
}

// TestOneRulePromotedAndRetiredOnTwoBranchesIsAGateFindingWithAWayThrough
// (A38): side promotes go.errors.2 and main retires it. A person who keeps
// main's rule file and both history lines, and commits past guard staged's
// refusal, gets one finding of check that names the rule and both moves. The
// way through its fix gives: the merge and main's commit dropped, side merged
// again and passed, then rule retire on the merge. validate and check then
// end done, with the promote and the retire in turn on one chain.
// Risk: two people who move one rule two ways merge a rulebook the gate
// passes, holding whichever status git kept, or the way through the fix
// gives does not reach one the gate passes.
// Cheaper: the gate's unit test holds the finding on hand-written lines; only
// the whole path holds that two real commands reach it and that the way
// through ends done.
func TestOneRulePromotedAndRetiredOnTwoBranchesIsAGateFindingWithAWayThrough(t *testing.T) {
	t.Parallel()
	dir, env := twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { promoteCiting(t, dir, env, "go.errors.2", "keep-a") },
		func() { retireCiting(t, dir, env, "go.errors.2", "keep-b") })
	mergeSide(t, dir, env, "language/go/rules/errors.yaml")
	refusedNaming(t, "guard staged on the merge", staged(t, dir, env), "both sides change status of rule:go.errors.2")
	commitAll(t, dir, env)

	r := gateCheck(t, dir, env)
	if r.code != 1 {
		t.Fatalf("check on the merge: exit %d, want findings (1)\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, w := range []string{"lifecycle field moved two ways", "rule:go.errors.2", "entry 3 (line 3)", "entry 3 (line 4)", "status proposed to active", "status proposed to retired"} {
		if !strings.Contains(flat(r.stdout), w) {
			t.Errorf("the listing does not say %q:\n%s%s", w, r.stdout, r.stderr)
		}
	}

	gitIn(t, dir, env, "reset", "-q", "--hard", "HEAD~2")
	mergeSide(t, dir, env)
	allowed(t, "guard staged on side merged alone", staged(t, dir, env))
	commitAll(t, dir, env)
	retireCiting(t, dir, env, "go.errors.2", "keep-b")
	allowed(t, "guard staged on the retire made on the merge", staged(t, dir, env))
	commitAll(t, dir, env)
	allowed(t, "validate after the way through", run(t, dir, env, "validate"))
	if r := gateCheck(t, dir, env); r.code != 0 || !strings.Contains(flat(r.stdout), "0 gate findings against base") {
		t.Fatalf("check after the way through: exit %d, want done (0) with no finding\n%s%s", r.code, r.stdout, r.stderr)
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

// ruleNewOn runs rule new in go.errors with the statement, backed by the
// base's source effective-go and no decision. With --own or a decision of its
// own, rule new also adds a source and a decision whose slugs it makes from the
// new rule's id, so two branches would clash on those keys as well, and
// rule renumber settles only the rule's (M2-17, reported to
// engine): the journey holds the clash renumber is for.
func ruleNewOn(t *testing.T, dir string, env map[string]string, statement string) {
	t.Helper()
	if r := run(t, dir, env, "rule", "new", "--concern", "go.errors", "--statement", statement, "--strength", "may",
		"--source", "effective-go", "--apply"); r.code != 0 {
		t.Fatalf("rule new %q: exit %d\n%s%s", statement, r.code, r.stdout, r.stderr)
	}
}

// TestAnIdBothBranchesTookIsSettledByRenumberAfterTheMerge: main and side
// each add a rule with rule new, and each takes go.errors.4. The merge holds
// both rules and both lines, and validate lists the clash; rule renumber on
// the merge gives the later rule go.errors.5, validate and check then end
// done, and the history of go.errors.5 holds the renumber.
// Risk: two people who each add a rule cannot reach a rulebook the gate
// passes, or the renumber's line is held against the merge.
// Cheaper: rule renumber's own journey holds a merged file written by hand;
// this holds what git leaves of two real rule news.
func TestAnIdBothBranchesTookIsSettledByRenumberAfterTheMerge(t *testing.T) {
	t.Parallel()
	dir, env := twoBranchRepo(t)
	twoBranches(t, dir, env,
		func() { ruleNewOn(t, dir, env, "Name the error's cause.") },
		func() { ruleNewOn(t, dir, env, "Keep the error's text short.") })
	if err := gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side"); err == nil {
		t.Fatal("two rule news at one place merged with no conflict")
	}
	appendedBoth(t, dir, env, "language/go/rules/errors.yaml", "history.jsonl")
	allowed(t, "guard staged on the merge", staged(t, dir, env))
	commitAll(t, dir, env)
	if v := run(t, dir, env, "validate"); v.code != 1 || !strings.Contains(v.stdout, "go.errors.4") {
		t.Fatalf("validate on the merge: exit %d, want findings (1) naming go.errors.4\n%s%s", v.code, v.stdout, v.stderr)
	}

	if r := run(t, dir, env, with([]string{"rule", "renumber", "go.errors.4"}, append(why(), "--apply")...)...); r.code != 0 {
		t.Fatalf("rule renumber: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	allowed(t, "guard staged on the renumber", staged(t, dir, env))
	commitAll(t, dir, env)
	allowed(t, "validate after the renumber", run(t, dir, env, "validate"))
	if r := gateCheck(t, dir, env); r.code != 0 || !strings.Contains(flat(r.stdout), "0 gate findings against base") {
		t.Fatalf("check after the renumber: exit %d, want done (0) with no finding\n%s%s", r.code, r.stdout, r.stderr)
	}
	if h := run(t, dir, env, "history", "go.errors.5"); h.code != 0 || !strings.Contains(h.stdout, "renumber") {
		t.Errorf("history go.errors.5: exit %d, want the renumber listed\n%s%s", h.code, h.stdout, h.stderr)
	}
}

// overlayGateRepo is the overlay fixture, its parent pinned to a release on
// this machine and fetched, committed on main and branched as gateBase, with
// the base ref named in the environment.
func overlayGateRepo(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = overlayRepo(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	shortFolders(t, env)
	localParent(t, dir, env)
	fetchParent(t, dir, env)
	gitIn(t, dir, env, "init", "-q")
	configtest.QuietRepo(t, dir)
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", "-M", "main")
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	return dir, env
}

// TestAnExclusionNumberBothBranchesTookIsSettledAsA38Says: the fixture lifted
// its exclusion of std.errors.3, number 1. Side excludes it again and lifts
// that; main excludes it again; each takes number 2. The merge is refused
// naming the exclusion, as A38 says. The way through it gives: the merge
// aborted, main's commit dropped, side merged again and passed, then rule
// exclude on the merge, which takes number 3. validate and check then end done.
// Risk: two excludes of one rule leave a record no command can settle, or
// the way A38 gives does not reach a rulebook the gate passes.
// Cheaper: the guard's merge journeys hold the refusal; only the whole path
// holds that the way through ends done.
func TestAnExclusionNumberBothBranchesTookIsSettledAsA38Says(t *testing.T) {
	t.Parallel()
	dir, env := overlayGateRepo(t)
	include := func() {
		if r := run(t, dir, env, "rule", "include", "std.errors.3", "--decision", "wrap-errors-again", "--apply"); r.code != 0 {
			t.Fatalf("rule include: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	twoBranches(t, dir, env,
		func() { exclude(t, "std.errors.3", "house-call")(dir, env); include() },
		func() { exclude(t, "std.errors.3", "house-call")(dir, env) })
	ours := read(t, dir, "history.jsonl")
	_ = gitTry(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side")
	gitIn(t, dir, env, "checkout", "--ours", "--", "exclusions.yaml")
	// ours's lines, then side's since the merge base that ours lacks, as
	// guard staged reads a merge: both excludes made in one second write one
	// line byte for byte, which ours already holds.
	merged := ours
	for _, l := range strings.SplitAfter(strings.TrimPrefix(gitIn(t, dir, env, "show", "side:history.jsonl"), gitIn(t, dir, env, "show", gateBase+":history.jsonl")), "\n") {
		if l != "" && !strings.Contains("\n"+ours, "\n"+l) {
			merged += l
		}
	}
	write(t, dir, "history.jsonl", merged)
	gitIn(t, dir, env, "add", "-A")
	refusedNaming(t, "two sides that took one exclusion number", staged(t, dir, env),
		"both sides change the exclusion fixture-base/std.errors.3/2 of exclusions.yaml since the merge base")

	gitIn(t, dir, env, "merge", "--abort")
	gitIn(t, dir, env, "reset", "-q", "--hard", "HEAD~1")
	gitIn(t, dir, env, "merge", "-q", "--no-ff", "--no-commit", "side")
	allowed(t, "guard staged on side merged alone", staged(t, dir, env))
	commitAll(t, dir, env)
	exclude(t, "std.errors.3", "house-call")(dir, env)
	if got := read(t, dir, "exclusions.yaml"); !strings.Contains(got, "rule: std.errors.3\n    number: 3\n") {
		t.Errorf("the exclusion made again on the merge does not take number 3:\n%s", got)
	}
	allowed(t, "guard staged on the exclusion made again", staged(t, dir, env))
	commitAll(t, dir, env)
	allowed(t, "validate after the way through", run(t, dir, env, "validate"))
	historyGatePasses(t, dir, env)
}

// historyGatePasses runs check over the overlay fixture and holds that the
// gate finds nothing in its history: every gate finding is one of the link's.
// The fixture's bindings are proved by no grid and two of them set wrapcheck
// differently, so check ends on findings there whatever the history holds;
// A38's claim is that the way through leaves the history the gate passes.
func historyGatePasses(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	// the gate's kinds that judge the book's bindings against its tools
	// (M3-17), not its history: the fixture's own bindings give some, as its
	// unproven bindings give proof findings, whatever its history.
	linkKinds := []string{"entry conflict", "planned past its zero-by", "unmapped tool entry", "binding with no adapter",
		"entry outside the adapter's tool range", "generated preset differs"}
	r := gateCheck(t, dir, env, "--json")
	var doc struct {
		Command string
		Gate    []struct{ Kind, Msg string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || doc.Command != "check" {
		t.Fatalf("check after the way through: exit %d, not check's one document: %v\n%s%s", r.code, err, r.stdout, r.stderr)
	}
	for _, f := range doc.Gate {
		if !slices.Contains(linkKinds, f.Kind) {
			t.Errorf("check after the way through: a %s finding of the history: %s", f.Kind, f.Msg)
		}
	}
}
