package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/dev/pinned"
)

// fakeTaskConfig is what a test asks of the stand-in task (standin_test.go).
type fakeTaskConfig struct {
	Fail []string // the tasks that fail
	Hang []string // the tasks that wait an hour, past any timeout a test gives
	Show []string // the variables whose values each call logs, in this order
	Kill []string // the tasks that end themselves by a signal, logging nothing
}

// installAs puts this test binary into dir as name, under the file name a program
// named so has here (proc.LocalFileName), and answers its path: a hard link to the
// binary where the file system makes one, which writes nothing, and else a copy,
// through WriteProgram.
func installAs(t *testing.T, dir, name string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, proc.LocalFileName(name))
	if os.Link(exe, p) == nil {
		return p
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteProgram(t, p, b)
	return p
}

// fakeTaskIn puts the stand-in task at dir's .tools/bin with cfg, dir its root, and answers
// the log it writes. .tools and the log stay out of git's sight.
func fakeTaskIn(t *testing.T, dir string, cfg fakeTaskConfig) string {
	t.Helper()
	bin := filepath.Join(dir, ".tools", "bin")
	installAs(t, bin, "task")
	log := filepath.Join(testenv.TempDir(t), "calls")
	put(t, bin, standinFile, "log="+log+"\nroot="+dir+"\nfail="+strings.Join(cfg.Fail, " ")+"\nhang="+strings.Join(cfg.Hang, " ")+"\nshow="+strings.Join(cfg.Show, " ")+"\nkill="+strings.Join(cfg.Kill, " ")+"\n")
	put(t, dir, ".git/info/exclude", ".tools\n")
	return log
}

// taskCalls is the stand-in task's log, one call a line, or nothing when it was never called.
func taskCalls(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// taskClone is a repository with one commit and the stand-in task at its .tools/bin with cfg.
// It answers the folder and the task's log.
func taskClone(t *testing.T, cfg fakeTaskConfig) (dir, log string) {
	t.Helper()
	dir = testenv.TempDir(t)
	gitIn(t, dir, "init", "-q", "-b", "topic")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	put(t, dir, "a.txt", "one\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "one")
	return dir, fakeTaskIn(t, dir, cfg)
}

// runnerIn is a runner over a clone whose stand-in task has cfg, made from environ, and the
// task's log and the buffer the runner prints to.
func runnerIn(t *testing.T, cfg fakeTaskConfig, environ []string) (*taskRunner, string, *bytes.Buffer) {
	t.Helper()
	dir, log := taskClone(t, cfg)
	var out bytes.Buffer
	r, err := newTaskRunner(t.Context(), dir, environ, &out, &out)
	if err != nil {
		t.Fatal(err)
	}
	return r, log, &out
}

// TestTaskEndSaysWhyATaskGaveNoCodeOfItsOwn holds taskEnd:
// a task's own code passes through and says nothing, and a run
// that did not reach its end, or a task ended by a signal, is exitFailed and
// says which. Before, a task ended by a signal failed the run with no word.
func TestTaskEndSaysWhyATaskGaveNoCodeOfItsOwn(t *testing.T) {
	for _, c := range []struct {
		name string
		code int
		err  error
		want int
		says string
	}{
		{"done", 0, nil, exitDone, ""},
		{"its own code", 3, nil, 3, ""},
		{"a signal", -1, nil, exitFailed, "was ended by a signal"},
		{"its timeout", -1, proc.Ended{Why: proc.WhyDeadline}, exitFailed, "did not run to its end"},
		{"refused", -1, proc.ErrRefused, exitFailed, "did not run to its end"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, says := taskEnd(c.code, c.err)
			if got != c.want || (c.says == "") != (says == "") || !strings.Contains(says, c.says) {
				t.Errorf("taskEnd(%d, %v) = %d, %q; want %d and words holding %q", c.code, c.err, got, says, c.want, c.says)
			}
		})
	}
}

// withinAMinute is the code run gives, failing the test if run has not ended a
// minute after it started: the runs below end in seconds, and a hung one would
// otherwise hold the test to its own deadline. It waits on a timer rather than
// reading the clock, which only the Clock adapter does (arch.ports.1).
func withinAMinute(t *testing.T, what string, run func() int) int {
	t.Helper()
	done := make(chan int, 1)
	go func() { done <- run() }()
	select {
	case code := <-done:
		return code
	case <-time.After(time.Minute):
		t.Fatalf("%s: the run had not ended a minute after it started", what)
		return 0
	}
}

// TestATaskThatHangsIsEndedAtItsTimeoutAndSaysSo: a task past
// the run's timeout is ended, its tree killed, and the run fails saying why,
// long before the task's own hour.
func TestATaskThatHangsIsEndedAtItsTimeoutAndSaysSo(t *testing.T) {
	r, _, out := runnerIn(t, fakeTaskConfig{Hang: []string{"warm"}}, configtest.Inherited())
	code := withinAMinute(t, "a hung task with a timeout of 2s", func() int {
		return r.runTask(t.Context(), 2*time.Second, "warm")
	})
	if code != exitFailed || !strings.Contains(out.String(), "task warm did not run to its end") || !strings.Contains(out.String(), "reached its timeout") {
		t.Errorf("a hung task: code %d, output %q; want %d and the words naming its deadline", code, out, exitFailed)
	}
}

// TestACancelledRunEndsItsTask: Ctrl+C cancels the context
// term.Main gives the command, and the task's tree is ended with it, not left to
// run on with no one waiting for it.
func TestACancelledRunEndsItsTask(t *testing.T) {
	r, _, out := runnerIn(t, fakeTaskConfig{Hang: []string{"warm"}}, configtest.Inherited())
	ctx, cancel := context.WithTimeoutCause(t.Context(), 2*time.Second, errors.New("the test's Ctrl+C"))
	defer cancel()
	code := withinAMinute(t, "a hung task whose context ends after 2s", func() int {
		return r.runTask(ctx, time.Hour, "warm")
	})
	if code != exitFailed || !strings.Contains(out.String(), "task warm did not run to its end") || !strings.Contains(out.String(), "context ended") {
		t.Errorf("a cancelled task: code %d, output %q; want %d and the words naming the cancel", code, out, exitFailed)
	}
}

// TestATaskEndedByASignalIsRefusedAndSaysSo: a task that is killed is refused with exitFailed and
// logs nothing, never a silent red. Whether the run can also say that it did not run
// to its end depends on the run reporting no exit code, which a system's own kill does not: that is
// taskEnd's table test, not this one, and the words come back at the go-proc pin that tells a run
// ended from outside on every system.
func TestATaskEndedByASignalIsRefusedAndSaysSo(t *testing.T) {
	t.Parallel()
	r, log, out := runnerIn(t, fakeTaskConfig{Kill: []string{"warm"}}, configtest.Inherited())
	if code := r.runTask(t.Context(), time.Minute, "warm"); code != exitFailed {
		t.Errorf("a task that was killed gave code %d, want %d:\n%s", code, exitFailed, out)
	}
	if got := taskCalls(t, log); got != nil {
		t.Errorf("a task that ended itself logged %q", got)
	}
}

// plantedSwitches are one variable of each kind switchPrefixes names, as a caller would set it for a
// landing to green a red tier, two of them in another case than their tool's.
func plantedSwitches() []string {
	return []string{
		"TASK_DRY=true", "task_silent=true",
		"GOLANGCI_DIFF_PROCESSOR_PATCH=none", "GOLANGCI_LINT_CACHEPROG=x",
		"pnpm_config_script_shell=x", "NPM_CONFIG_SCRIPT_SHELL=x",
		"NODE_OPTIONS=--require=x", "GOCACHEPROG=x", "GOENV=x",
	}
}

// plantedLeaks are variables the allowlist drops that no prefix of switchPrefixes names, as a
// caller would set them for a landing: git's config from the environment, go's own flags, caches,
// experiments and cgo, one of them in another case than go's.
func plantedLeaks() []string {
	return []string{
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.pager", "GIT_CONFIG_VALUE_0=planted", "GIT_CONFIG_PARAMETERS='core.pager'='planted'",
		"GOFLAGS=-planted", "GOMODCACHE=planted", "GOCACHE=planted", "gocache=planted", "GOEXPERIMENT=planted", "GODEBUG=planted=1", "CGO_ENABLED=planted",
	}
}

// TestGoenvOffIsNoSwitch: GOENV=off, exactly, is what allowed gives every member and so what landing run
// gives the landing; it makes go read no file of variables, and is no switch. Any other GOENV is one: a path, an
// empty value, another case of the value, and the name in lower case. Planted failure: GOENV=off refused as any GOENV
// is, as before.
func TestGoenvOffIsNoSwitch(t *testing.T) {
	t.Parallel()
	for kv, want := range map[string]bool{
		"GOENV=off": false, "GOENV=/some/file": true, "GOENV=": true, "GOENV": true, "goenv=x": true, "GOENV=OFF": true, "goenv=off": true,
	} {
		if got := isSwitch(kv); got != want {
			t.Errorf("isSwitch(%q) = %v, want %v", kv, got, want)
		}
	}
}

// TestIsSwitchNamesOnlyTheToolsPrefixes holds the refusal of landing begin, check and merge to its prefixes: a
// name that only holds one, or is one less a letter, is no switch, and neither is a variable a member needs from its
// caller.
func TestIsSwitchNamesOnlyTheToolsPrefixes(t *testing.T) {
	t.Parallel()
	keep := []string{"GOWORK=off", "SKIP_UNCHANGED=1", "GOFLAGS=-mod=readonly", "GOCACHE=c", "PNPM_HOME=p", "NODE_ENV=test",
		"MY_TASK_DRY=1", "TASKS=1", "GOLANGCI=1", "NPM_CONFIG=1", "pnpm_config=1"}
	got := slices.DeleteFunc(append(slices.Clone(keep), plantedSwitches()...), isSwitch)
	if !slices.Equal(got, keep) {
		t.Errorf("the switch cut kept %q, want %q", got, keep)
	}
}

// TestGateKeptGivesEachNameItsReason holds the gate's table: each name has a reason, is listed once
// in any case, and is none of the system's, which go-proc names (proc.Needed, proc.HomeEnv).
func TestGateKeptGivesEachNameItsReason(t *testing.T) {
	t.Parallel()
	system := proc.Needed()
	for _, kv := range proc.HomeEnv(proc.NeutralDir()) {
		k, _, _ := strings.Cut(kv, "=")
		system = append(system, k)
	}
	seen := map[string]bool{}
	for _, k := range gateKept() {
		if strings.TrimSpace(k.why) == "" {
			t.Errorf("%s is kept with no reason", k.name)
		}
		if seen[strings.ToUpper(k.name)] {
			t.Errorf("%s is listed twice", k.name)
		}
		seen[strings.ToUpper(k.name)] = true
		if slices.ContainsFunc(system, func(n string) bool { return strings.EqualFold(n, k.name) }) {
			t.Errorf("%s is a system variable, which go-proc names, not the gate", k.name)
		}
	}
}

// TestTheBrowserEnginesReachTheMembers: GRAGAS_BROWSER_ENGINES, which CI's landing and a builder's static job set
// to chromium on the run of their members, reaches explorer-test through the allowlist in any case, as a name the
// table does not hold does not. Planted failure: the name left out of gateKept was dropped, so the static job ran
// WebKit with Chromium's libraries alone and was red.
func TestTheBrowserEnginesReachTheMembers(t *testing.T) {
	t.Parallel()
	for _, kv := range []string{"GRAGAS_BROWSER_ENGINES=chromium", "gragas_browser_engines=chromium"} {
		got, err := allowed(t.Context(), append(configtest.Inherited(), kv, "GRAGAS_NOT_KEPT=1"))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(got, kv) {
			t.Errorf("%s is dropped from the members' environment, so explorer-test runs both engines", kv)
		}
		if slices.Contains(got, "GRAGAS_NOT_KEPT=1") {
			t.Error("GRAGAS_NOT_KEPT, a name no table holds, reaches the members")
		}
	}
}

// TestTheActionsWordsReachTheMembers: GITHUB_ACTIONS and CI reach the members through the allowlist, so a member
// run by landing knows where it runs. Risk: the preset step left out with exit 0 on GitHub, since it sees neither.
func TestTheActionsWordsReachTheMembers(t *testing.T) {
	t.Parallel()
	for _, kv := range []string{"GITHUB_ACTIONS=true", "CI=true"} {
		got, err := allowed(t.Context(), append(configtest.Inherited(), kv))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(got, kv) {
			t.Errorf("%s is dropped from the members' environment", kv)
		}
	}
}

// TestTheReleasesFolderReachesTheMembers: GRAGAS_DEV_RELEASES, which gate/ci-prepare.sh sets to the folder it
// placed the rulebook release in, reaches the explorer's tests through the allowlist. Planted failure: the name
// left out of gateKept was dropped, so the night's release run found no release under .tools/releases.
func TestTheReleasesFolderReachesTheMembers(t *testing.T) {
	t.Parallel()
	kv := pinned.ReleasesVar + "=" + testenv.TempDir(t)
	got, err := allowed(t.Context(), append(configtest.Inherited(), kv))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, kv) {
		t.Errorf("%s is dropped from the members' environment, so the explorer's tests look under .tools/releases", pinned.ReleasesVar)
	}
}

// TestTheRunReadsGoPrivateFromThePersonsOwnFileAlone holds the private-module names:
// GOPRIVATE, GONOPROXY and GONOSUMDB reach a tier as go reads them from the person's own go env -w file at
// its default place under the home, and a GOENV the caller sets names no file they are read from; every member's go
// has GOENV off. Planted failure: goPrivate run with the caller's GOENV, and the caller's file's GONOSUMDB reaches the
// tier, with no GOPRIVATE beside it.
func TestTheRunReadsGoPrivateFromThePersonsOwnFileAlone(t *testing.T) {
	t.Parallel()
	home := proc.HomeEnv(testenv.TempDir(t))
	var names []string
	for _, kv := range home {
		k, v, _ := strings.Cut(kv, "=")
		names = append(names, k)
		if err := os.MkdirAll(v, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// GONOPROXY=none is testenv.GoOffline's: the person's own file is what this test reads it from.
	env := append(withoutVars(configtest.Inherited(), append(names, "GOENV", "GONOPROXY")), home...)
	// go writes its telemetry to this home after it exits, which the removal at the test's end meets.
	off := exec.CommandContext(t.Context(), "go", "telemetry", "off")
	off.Env = env
	if said, err := off.CombinedOutput(); err != nil {
		t.Fatalf("go telemetry off: %v: %s", err, said)
	}
	cmd := exec.CommandContext(t.Context(), "go", "env", "GOENV")
	cmd.Env = env
	b, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Dir(strings.TrimSpace(string(b))), filepath.Base(strings.TrimSpace(string(b))), "GOPRIVATE=person.example/*\n")
	callers := filepath.Join(testenv.TempDir(t), "env")
	put(t, filepath.Dir(callers), filepath.Base(callers), "GONOSUMDB=planted.example/*\n")
	show := append(goPrivateNames(), "GOENV")
	r, log, out := runnerIn(t, fakeTaskConfig{Show: show}, append(env, "GOENV="+callers))
	if code := r.runTask(t.Context(), time.Minute, "warm"); code != exitDone {
		t.Fatalf("the task failed with %d:\n%s", code, out.String())
	}
	want := []string{"warm GOPRIVATE=person.example/* GONOPROXY=person.example/* GONOSUMDB=person.example/* GOENV=off @here"}
	if got := taskCalls(t, log); !slices.Equal(got, want) {
		t.Errorf("the run called task with %q, want %q", got, want)
	}
}

func FuzzParseGoPrivate(f *testing.F) {
	for _, seed := range []string{
		`{"GOPRIVATE":"example.com/*","GONOPROXY":"","GONOSUMDB":"example.com/*"}`,
		`{}`, `null`, `[]`, `{"GOPRIVATE": 5}`, `{"goprivate":"x"}`, `{"GOPRIVATE":"a=b"}`, "{",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		set, err := parseGoPrivate(data)
		if err != nil && set != nil {
			t.Fatalf("parseGoPrivate(%q) = %q with error %v: an error answers no variables", data, set, err)
		}
		names, next := goPrivateNames(), 0
		for _, kv := range set {
			k, v, _ := strings.Cut(kv, "=")
			j := slices.Index(names[next:], k)
			if j < 0 || v == "" {
				t.Fatalf("parseGoPrivate(%q) = %q: %q is not a set name of goPrivateNames, once and in order", data, set, kv)
			}
			next += j + 1
		}
		if again, err2 := parseGoPrivate(data); !slices.Equal(again, set) || (err2 == nil) != (err == nil) {
			t.Fatalf("parseGoPrivate(%q) answered %q, %v and then %q, %v", data, set, err, again, err2)
		}
	})
}
