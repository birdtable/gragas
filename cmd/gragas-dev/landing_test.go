package main

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// landingFixture is a repository whose origin is a second repository of the test's own: main holds one commit and
// a clone of it has main merged into a branch (the tree under landing). The origin can move on.
func landingFixture(t *testing.T) (origin, clone string) {
	t.Helper()
	origin = fixture(t, map[string]string{"a.txt": "one\n"})
	git(t, origin, "init", "-q", "-b", "main")
	gittest.SetConfig(t, origin, "gc.auto", "0")
	gittest.SetConfig(t, origin, "maintenance.auto", "false")
	git(t, origin, "add", "-A")
	git(t, origin, "commit", "-q", "-m", "one")
	clone = testenv.TempDir(t)
	git(t, clone, "clone", "-q", origin, ".")
	gittest.SetConfig(t, clone, "gc.auto", "0")
	gittest.SetConfig(t, clone, "maintenance.auto", "false")
	git(t, clone, "checkout", "-q", "-b", "pr")
	return origin, clone
}

// landingMoves commits to the origin's branch, as another lander's merge does.
func landingMoves(t *testing.T, origin, file string) {
	t.Helper()
	write(t, origin, file, "more\n")
	git(t, origin, "add", "-A")
	git(t, origin, "commit", "-q", "-m", file)
}

func landingSha(t *testing.T, dir, rev string) string {
	t.Helper()
	got := configtest.MustGit(t, "", configtest.Inherited(), "-C", dir, "rev-parse", rev)
	return strings.TrimSpace(string(got))
}

// landingGHOf is a GitHub of the test's own: the pull request's base, and a merge that says it was asked.
type landingGHOf struct {
	base   string
	merged []string
}

func (g *landingGHOf) gh() landingGH {
	return landingGH{
		base: func(context.Context, string, string) (string, error) { return g.base, nil },
		merge: func(_ context.Context, _, number, head string) error {
			g.merged = append(g.merged, number+"@"+head)
			return nil
		},
	}
}

// landingRunOf runs the landing command with the test's environment less the tools' switches: the test
// environment sets GOENV=off, which the landing refuses as it refuses any GOENV.
func landingRunOf(t *testing.T, gh landingGH, args ...string) (int, string) {
	t.Helper()
	return landingUnder(t, slices.DeleteFunc(configtest.Inherited(), isSwitch), gh, args...)
}

// landingUnder is landingRunOf with environ the environment the command is given.
func landingUnder(t *testing.T, environ []string, gh landingGH, args ...string) (int, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := runLanding(t.Context(), args, environ, gh, &out, &errs)
	return code, out.String() + errs.String()
}

// TestLandingRunGivesTaskNoSwitchOfATool: landing run starts the clone's task landing, and a red
// landing is red, under a variable of each kind that switches a tool of the tiers. The stand-in task, as go-task
// does, exits 0 for any task under TASK_DRY, and logs each switch it is given; nor is task given any of plantedLeaks,
// which the allowlist drops. Planted failure: run started with the caller's environment whole
// is green over the red tree and logs every switch and leak.
func TestLandingRunGivesTaskNoSwitchOfATool(t *testing.T) {
	t.Parallel()
	environ := append(append(configtest.Inherited(), plantedSwitches()...), plantedLeaks()...)
	dir, log := taskClone(t, fakeTaskConfig{})
	if code, out := landingUnder(t, environ, landingGH{}, "run", "-C", dir); code != exitDone {
		t.Fatalf("landing run of a green tree: %d\n%s", code, out)
	}
	red, redLog := taskClone(t, fakeTaskConfig{Fail: []string{"landing"}})
	if code, out := landingUnder(t, environ, landingGH{}, "run", "-C", red); code == exitDone {
		t.Errorf("landing run of a red tree under TASK_DRY is green\n%s", out)
	}
	for _, c := range [][]string{taskCalls(t, log), taskCalls(t, redLog)} {
		if !slices.Equal(c, []string{"landing @here"}) {
			t.Errorf("task was called as %q, want once as landing with no switch", c)
		}
	}
}

// TestLandingRunGivesTaskNoIndexOfTheCallers: a GIT_INDEX_FILE in the lander's environment is the
// lander's, never git's, and an index at the base, or an empty one, would make every member's inputs read as
// unchanged or list no file; landing run hands task landing none. Planted failure: GIT_INDEX_FILE back in gateKept,
// and task is given the lander's index.
func TestLandingRunGivesTaskNoIndexOfTheCallers(t *testing.T) {
	t.Parallel()
	dir, log := taskClone(t, fakeTaskConfig{Show: []string{"GIT_INDEX_FILE"}})
	environ := append(slices.DeleteFunc(configtest.Inherited(), isSwitch), "GIT_INDEX_FILE="+filepath.Join(testenv.TempDir(t), "callers-index"))
	if code, out := landingUnder(t, environ, landingGH{}, "run", "-C", dir); code != exitDone {
		t.Fatalf("landing run of a green tree: %d\n%s", code, out)
	}
	if got, want := taskCalls(t, log), []string{"landing GIT_INDEX_FILE= @here"}; !slices.Equal(got, want) {
		t.Errorf("task was called as %q, want %q: the lander's index reached it", got, want)
	}
}

// TestLandingRefusesAnEnvironmentThatHoldsASwitch: begin, check and merge refuse while a tool's
// switch is set, naming it, so a lander who ran task landing under TASK_DRY, not landing run, never merges; and
// merge asks GitHub for nothing. Each of plantedSwitches is held, one name of every prefix the run cuts, and a
// lower-case name too. Planted failures: no refusal, and merge merges; a prefix left out of switchPrefixes.
func TestLandingRefusesAnEnvironmentThatHoldsASwitch(t *testing.T) {
	t.Parallel()
	_, clone := landingFixture(t)
	tested := landingSha(t, clone, "origin/main")
	for _, sw := range append(plantedSwitches(), "TASK_DRY=true", "task_dry=true") {
		g := &landingGHOf{base: "main"}
		environ := append(slices.DeleteFunc(configtest.Inherited(), isSwitch), sw)
		for _, args := range [][]string{
			{"begin", "-C", clone},
			{"check", "--tested", tested, "-C", clone},
			{"merge", "7", "--head", tested, "--tested", tested, "-C", clone},
		} {
			name, _, _ := strings.Cut(sw, "=")
			code, out := landingUnder(t, environ, g.gh(), args...)
			if code != exitFailed || !strings.Contains(out, "refused: "+name+" is set") {
				t.Errorf("%s under %s: %d, want refused naming it\n%s", args[0], sw, code, out)
			}
		}
		if len(g.merged) != 0 {
			t.Errorf("under %s GitHub was asked to merge %q", sw, g.merged)
		}
	}
}

// TestLandingMergeRefusesAMainThatMovedAfterTheRun: the tree was merged with main at one commit,
// another lander merged a second commit before this one's merge, and merge refuses, naming the sha it tested on
// and the one origin/main now holds, and asks GitHub for no merge. Planted failures: a merge that never fetches,
// compares nothing, or merges first.
func TestLandingMergeRefusesAMainThatMovedAfterTheRun(t *testing.T) {
	t.Parallel()
	origin, clone := landingFixture(t)
	tested := landingSha(t, clone, "refs/remotes/origin/main")
	head := strings.Repeat("a", 40)
	g := &landingGHOf{base: "main"}

	if code, out := landingRunOf(t, g.gh(), "begin", "-C", clone); code != exitDone || !strings.Contains(out, tested) {
		t.Fatalf("begin = %d %q, want 0 naming %s", code, out, tested)
	}
	if code, out := landingRunOf(t, g.gh(), "merge", "7", "--head", head, "--tested", tested, "-C", clone); code != exitDone || len(g.merged) != 1 || g.merged[0] != "7@"+head {
		t.Fatalf("merge with main unmoved = %d %q, merged %v, want 0 and the merge of 7 at the head", code, out, g.merged)
	}

	g.merged = nil
	landingMoves(t, origin, "b.txt")
	moved := landingSha(t, origin, "main")
	code, out := landingRunOf(t, g.gh(), "merge", "7", "--head", head, "--tested", tested, "-C", clone)
	if code != exitFailed || !strings.Contains(out, tested) || !strings.Contains(out, moved) || len(g.merged) != 0 {
		t.Errorf("merge with main moved = %d %q, merged %v, want a refusal naming %s and %s, and no merge", code, out, g.merged, tested, moved)
	}
}

// TestLandingMergeIsNotSatisfiedByATreeThatHoldsTheNewMain: a lander refused at the merge who merges the new main
// into the tree and asks again with the sha of the run that was refused gets a refusal still: the sha is the
// run's, never the tree's. Planted failure: a merge that compares against the tree's own main.
func TestLandingMergeIsNotSatisfiedByATreeThatHoldsTheNewMain(t *testing.T) {
	t.Parallel()
	origin, clone := landingFixture(t)
	tested := landingSha(t, clone, "refs/remotes/origin/main")
	landingMoves(t, origin, "b.txt")
	git(t, clone, "pull", "-q", "--no-rebase", "origin", "main")
	g := &landingGHOf{base: "main"}
	code, out := landingRunOf(t, g.gh(), "merge", "7", "--head", strings.Repeat("b", 40), "--tested", tested, "-C", clone)
	if code != exitFailed || !strings.Contains(out, tested) || len(g.merged) != 0 {
		t.Errorf("merge on a re-merged tree = %d %q, merged %v, want a refusal and no merge", code, out, g.merged)
	}
}

// TestLandingMergeTakesTheBaseFromThePullRequest: a pull request into release-1 is held to release-1's tip, and
// a move of main does not refuse it. Planted failure: a merge that always reads main.
func TestLandingMergeTakesTheBaseFromThePullRequest(t *testing.T) {
	t.Parallel()
	origin, clone := landingFixture(t)
	git(t, origin, "branch", "release-1")
	git(t, clone, "fetch", "-q", "origin")
	tested := landingSha(t, clone, "refs/remotes/origin/release-1")
	head := strings.Repeat("c", 40)
	landingMoves(t, origin, "b.txt") // main moves; release-1 does not
	g := &landingGHOf{base: "release-1"}
	if code, out := landingRunOf(t, g.gh(), "merge", "9", "--head", head, "--tested", tested, "-C", clone); code != exitDone || len(g.merged) != 1 {
		t.Fatalf("merge into release-1 = %d %q, merged %v, want 0 and the merge", code, out, g.merged)
	}
	git(t, origin, "checkout", "-q", "release-1")
	landingMoves(t, origin, "c.txt")
	g.merged = nil
	if code, out := landingRunOf(t, g.gh(), "merge", "9", "--head", head, "--tested", tested, "-C", clone); code != exitFailed || len(g.merged) != 0 || !strings.Contains(out, "release-1") {
		t.Errorf("merge after release-1 moved = %d %q, merged %v, want a refusal naming release-1", code, out, g.merged)
	}
}

// TestLandingBeginRefusesATreeThatDoesNotHoldMain: a tree not merged with origin/main was not tested on it.
func TestLandingBeginRefusesATreeThatDoesNotHoldMain(t *testing.T) {
	t.Parallel()
	origin, clone := landingFixture(t)
	landingMoves(t, origin, "b.txt")
	git(t, clone, "fetch", "-q", "origin")
	g := &landingGHOf{base: "main"}
	if code, out := landingRunOf(t, g.gh(), "begin", "-C", clone); code != exitFailed || !strings.Contains(out, "does not hold") {
		t.Errorf("begin on a tree behind origin/main = %d %q, want a refusal", code, out)
	}
}

// TestLandingCheckAndUsage: check refuses a moved base by name, and a missing word, sha or branch is a usage error
// or a refusal, never a merge.
func TestLandingCheckAndUsage(t *testing.T) {
	t.Parallel()
	origin, clone := landingFixture(t)
	tested := landingSha(t, clone, "refs/remotes/origin/main")
	g := &landingGHOf{base: "main"}
	if code, _ := landingRunOf(t, g.gh(), "check", "--tested", tested, "-C", clone); code != exitDone {
		t.Errorf("check unmoved = %d, want 0", code)
	}
	landingMoves(t, origin, "b.txt")
	if code, out := landingRunOf(t, g.gh(), "check", "--tested", tested, "-C", clone); code != exitFailed || !strings.Contains(out, tested) {
		t.Errorf("check moved = %d %q, want a refusal naming %s", code, out, tested)
	}
	for _, args := range [][]string{{}, {"land"}, {"check", "-C", clone}, {"merge", "7", "--tested", tested, "-C", clone}, {"merge", "--head", tested}, {"merge", "feature", "--head", tested, "--tested", tested, "-C", clone}, {"merge", "7x", "--head", tested, "--tested", tested, "-C", clone}, {"check", "--tested", "abc", "-C", clone}} {
		if code, _ := landingRunOf(t, g.gh(), args...); code != exitUsage || len(g.merged) != 0 {
			t.Errorf("landing %v = %d, want usage and no merge", args, code)
		}
	}
	bad := &landingGHOf{base: "--upload-pack=x"}
	if code, _ := landingRunOf(t, bad.gh(), "merge", "7", "--head", tested, "--tested", tested, "-C", clone); code != exitFailed || len(bad.merged) != 0 {
		t.Errorf("a base that is no branch name = %d, merged %v, want a refusal and no merge", code, bad.merged)
	}
}

// TestLandingIsNotRefusedForTheEnvironmentLandingRunBuilds: landing run gives the landing the
// environment allowed builds, which holds GOENV=off, and the Taskfile's first step, landing begin, then judges that
// environment; so begin, check and merge are not refused for a switch under it. Planted failure: isSwitch refusing
// GOENV=off, as it did, and every landing stops at its first step.
func TestLandingIsNotRefusedForTheEnvironmentLandingRunBuilds(t *testing.T) {
	t.Parallel()
	_, clone := landingFixture(t)
	tested := landingSha(t, clone, "origin/main")
	environ, err := allowed(t.Context(), configtest.Inherited())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(environ, "GOENV=off") {
		t.Fatalf("the environment allowed builds holds no GOENV=off: %q", environ)
	}
	g := &landingGHOf{base: "main"}
	for _, args := range [][]string{
		{"begin", "-C", clone},
		{"check", "--tested", tested, "-C", clone},
		{"merge", "7", "--head", tested, "--tested", tested, "-C", clone},
	} {
		if _, out := landingUnder(t, environ, g.gh(), args...); strings.Contains(out, "which a tool of the landing obeys") {
			t.Errorf("%s was refused for the environment landing run builds:\n%s", args[0], out)
		}
	}
}

// TestLandingMembersRunsEveryMemberPastARedOne: task landing's run of its members runs each in order
// whatever the one before it ended, names each red one as it ends and in the closing line, and ends failed when any
// was red, done when none was. The plant is a known red early on, pre-push, and a red goldens after it: the goldens
// still run, and both reds are named. Planted failure: a run that stops at the first red member, as go-task's cmds
// did, and landing-goldens is never called, so a known red hides the goldens' own.
func TestLandingMembersRunsEveryMemberPastARedOne(t *testing.T) {
	t.Parallel()
	members := []string{"members", "pre-push:1m", "warm:1m", "full:1m", "landing-goldens:1m"}
	all := []string{"pre-push @here", "warm @here", "full @here", "landing-goldens @here"}
	for _, c := range []struct {
		name string
		fail []string
		code int
		says []string
	}{
		{"green", nil, exitDone, []string{"  done   every member of the landing is green, 4 of 4\n"}},
		{"an early red", []string{"pre-push"}, exitFailed, []string{"landing: pre-push is red, exit 1; the members after it run all the same\n", "  failed   1 of 4 members of the landing red: pre-push\n"}},
		{"an early red and the goldens red", []string{"pre-push", "landing-goldens"}, exitFailed, []string{"landing: pre-push is red", "  failed   2 of 4 members of the landing red: pre-push, landing-goldens\n"}},
		{"the last member alone red", []string{"landing-goldens"}, exitFailed, []string{"  failed   1 of 4 members of the landing red: landing-goldens\n"}},
	} {
		dir, log := taskClone(t, fakeTaskConfig{Fail: c.fail})
		code, out := landingRunOf(t, landingGH{}, append([]string{members[0], "-C", dir}, members[1:]...)...)
		if code != c.code || !slices.Equal(taskCalls(t, log), all) {
			t.Errorf("%s: landing members = %d, task called as %q, want %d and every member in order %q\n%s", c.name, code, taskCalls(t, log), c.code, all, out)
		}
		for _, s := range c.says {
			if !strings.Contains(out, s) {
				t.Errorf("%s: the run does not say %q:\n%s", c.name, s, out)
			}
		}
	}
}

// stopOnWords is the output of a run that calls stop once words have been written to it: the signal a test that
// ends a run while a member waits waits on. Its writes come from the run's own goroutines, so a lock guards them.
type stopOnWords struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	words string
	stop  context.CancelFunc
}

func (s *stopOnWords) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.buf.Write(p)
	if strings.Contains(s.buf.String(), s.words) {
		s.stop()
	}
	return n, err
}

func (s *stopOnWords) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// TestLandingMembersStopsWhenItIsStopped: when the context ends (Ctrl+C or SIGTERM) while a member
// runs, landing members starts no member after it and names those not run, never red, in a closing line of their
// own; the member it cut is red, and the run ends failed. The plant is warm hanging, the context ended once warm has
// started. Planted failure: the loop goes on, go-proc starts nothing on the ended context and answers an error,
// and full and landing-goldens are named red though neither ran.
func TestLandingMembersStopsWhenItIsStopped(t *testing.T) {
	t.Parallel()
	dir, log := taskClone(t, fakeTaskConfig{Hang: []string{"warm"}})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	out := &stopOnWords{words: "standin: warm waits\n", stop: cancel}
	code := withinAMinute(t, "landing members, stopped in warm", func() int {
		return runLanding(ctx, []string{"members", "-C", dir, "pre-push:1m", "warm:1m", "full:1m", "landing-goldens:1m"},
			slices.DeleteFunc(configtest.Inherited(), isSwitch), landingGH{}, out, out)
	})
	said := out.String()
	// the hung warm logs nothing; full and landing-goldens are never started
	if want := []string{"pre-push @here"}; code != exitFailed || !slices.Equal(taskCalls(t, log), want) {
		t.Errorf("landing members, stopped in warm = %d, task called as %q, want %d and %q\n%s", code, taskCalls(t, log), exitFailed, want, said)
	}
	for _, s := range []string{"  failed   the landing was stopped, 2 of 4 members not run: full, landing-goldens\n", "  failed   1 of 4 members of the landing red: warm\n"} {
		if !strings.Contains(said, s) {
			t.Errorf("the stopped run does not say %q:\n%s", s, said)
		}
	}
	if strings.Contains(said, "the members after it run all the same") {
		t.Errorf("the stopped run says the members after the cut one run:\n%s", said)
	}
}

// TestLandingMembersGivesEachMemberTheCallLimit: landing members with -call-limit gives each member's task CALL_LIMIT on
// its command line, the duration as Go writes it, and with none gives none. Risk: the members run with the environment
// cut to the allowlist, so a limit on task landing's own command line reaches no member, and the rulebook member's
// gragas check holds each plugin call to the product's limit on a loaded runner, red over a correct rulebook. The row
// with no limit is the in-test control: the same members, called with no variable.
func TestLandingMembersGivesEachMemberTheCallLimit(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		flags, want []string
	}{
		{nil, []string{"warm @here", "full @here"}},
		{[]string{"-call-limit", "2m"}, []string{"warm CALL_LIMIT=2m0s @here", "full CALL_LIMIT=2m0s @here"}},
	} {
		dir, log := taskClone(t, fakeTaskConfig{})
		args := append(append([]string{"members", "-C", dir}, c.flags...), "warm:1m", "full:1m")
		if code, out := landingRunOf(t, landingGH{}, args...); code != exitDone || !slices.Equal(taskCalls(t, log), c.want) {
			t.Errorf("landing members %q = %d, task called as %q, want done and %q\n%s", c.flags, code, taskCalls(t, log), c.want, out)
		}
	}
}

// TestLandingMembersRefusesWhatIsNoMemberList: landing members with no member, a name that is no task name, a member
// named twice, a timeout that is no positive duration or a call limit that is no duration or is below zero is a usage
// error, and no task is called.
func TestLandingMembersRefusesWhatIsNoMemberList(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"pre-push"}, {"pre-push:"}, {"pre-push:0s"}, {"pre-push:-1m"}, {"pre-push:soon"}, {"-x:1m"}, {"Pre-push:1m"}, {"a b:1m"}, {"full:1m", "full:1m"},
		{"-call-limit", "-1s", "full:1m"}, {"-call-limit", "soon", "full:1m"}, {"-call-limit", "2m"}} {
		dir, log := taskClone(t, fakeTaskConfig{})
		if code, out := landingRunOf(t, landingGH{}, append([]string{"members", "-C", dir}, args...)...); code != exitUsage || len(taskCalls(t, log)) != 0 {
			t.Errorf("landing members %q = %d, task called as %q, want usage and no call\n%s", args, code, taskCalls(t, log), out)
		}
	}
}
