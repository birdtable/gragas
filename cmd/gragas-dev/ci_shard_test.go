package main

import (
	"bytes"
	"strings"
	"testing"
)

// shardEventsOf is the events of one test of package p that logged text and then ended with
// action, as go test -json writes them.
func shardEventsOf(p, name, text, action string) []shardEvent {
	return []shardEvent{
		{Action: "run", Package: p, Test: name},
		{Action: "output", Package: p, Test: name, Output: "    x_test.go:9: " + text + "\n"},
		{Action: action, Package: p, Test: name},
	}
}

// TestAShardIsRedOnAFailureAndOnASkipNothingExcuses: a test that passed is counted; a test that
// failed is red and its output is printed; a skip whose last logged line ends "on <system> alone"
// naming no system of the runner is for another system and passes; a skip that names the runner's
// own system, one that says nothing of a system, and one that logs nothing, are each red; a go
// test that failed with no failed test of its own is red, and so is a run with no test passed.
// Planted failure: each of those, one a case. Risk: a skip, as a mount test that cannot mount,
// counted as a pass, so a shard is green with a test never run.
func TestAShardIsRedOnAFailureAndOnASkipNothingExcuses(t *testing.T) {
	t.Parallel()
	pass := shardEventsOf("p", "TestOk", "fine", "pass")
	cases := []struct {
		name   string
		events []shardEvent
		ok     bool
		red    bool
		want   string
	}{
		{"only passes", pass, true, false, "1 passed, 0 failed, 0 skipped"},
		{"a skip for another system", append(slicesClone(pass), shardEventsOf("p", "TestWin", "it runs on Windows alone", "skip")...), true, false, "1 skipped, 1 of them for another system"},
		{"a skip for two other systems", append(slicesClone(pass), shardEventsOf("p", "TestWin", "it runs on macOS and Windows alone", "skip")...), true, false, "1 of them for another system"},
		{"a skip for the runner's own system", append(slicesClone(pass), shardEventsOf("p", "TestHere", "it runs on Linux alone", "skip")...), true, true, "1 skipped, 0 of them"},
		{"a skip for a list that holds the runner", append(slicesClone(pass), shardEventsOf("p", "TestHere", "it runs on Linux, macOS and Windows alone", "skip")...), true, true, "0 of them"},
		{"a skip with no system", append(slicesClone(pass), shardEventsOf("p", "TestNs", "not in a mount namespace this process may mount in", "skip")...), true, true, "1 skipped, 0 of them"},
		{"a skip that logged nothing", append(slicesClone(pass), shardEvent{Action: "skip", Package: "p", Test: "TestSilent"}), true, true, "1 skipped, 0 of them"},
		{"a failed test", append(slicesClone(pass), shardEventsOf("p", "TestBad", "boom", "fail")...), false, true, "1 failed"},
		{"a failed go test with no failed test", pass, false, true, "1 failed"},
		{"no test passed", nil, true, true, "0 passed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			report, red := shardVerdict("base", "Linux", shardRun{events: c.events, ok: c.ok}, nil)
			if red != c.red || !strings.Contains(report, c.want) {
				t.Errorf("red %v, report %q; want red %v and %q in it", red, report, c.red, c.want)
			}
		})
	}
	report, _ := shardVerdict("base", "Linux", shardRun{events: shardEventsOf("p", "TestBad", "boom", "fail"), ok: false}, nil)
	if !strings.Contains(report, "boom") {
		t.Errorf("the report of a failed test does not hold its output: %q", report)
	}
}

// TestTheRaceRunOfAShardIsJudgedWithItsPlainRun: a race run that failed or wrote nothing and did
// not end with success is red; a race run that passed leaves the verdict to the plain run, and
// its skips are not counted.
// Planted failure: a failed race test under a green plain run. Risk: a data race that fails only
// the race run, reported green.
func TestTheRaceRunOfAShardIsJudgedWithItsPlainRun(t *testing.T) {
	t.Parallel()
	pass := shardRun{events: shardEventsOf("p", "TestOk", "fine", "pass"), ok: true}
	if report, red := shardVerdict("race", "Linux", pass, &pass); red || !strings.Contains(report, "under -race: 1 passed, 0 failed") {
		t.Errorf("a passing race run: red %v, %q", red, report)
	}
	bad := shardRun{events: shardEventsOf("p", "TestRace", "DATA RACE", "fail"), ok: false}
	if _, red := shardVerdict("race", "Linux", pass, &bad); !red {
		t.Error("a failed race run under a green plain run is not red")
	}
	if report, red := shardVerdict("race", "Linux", pass, &shardRun{}); !red || !strings.Contains(report, "the race run wrote nothing") {
		t.Errorf("a race run that wrote nothing and failed: red %v, %q", red, report)
	}
	skipped := shardRun{events: append(shardEventsOf("p", "TestOk", "fine", "pass"), shardEventsOf("p", "TestNs", "no namespace", "skip")...), ok: true}
	if _, red := shardVerdict("race", "Linux", pass, &skipped); red {
		t.Error("a skip in the race run is counted: it is the plain run's own test, judged there")
	}
}

// TestAPackageThatFailedWithNoFailedTestPrintsItsPanic: a package past its time limit says why in
// output that names no test, and the report holds the head of its panic and the end of what it
// wrote.
// Planted failure: a package fail event and a panic line. Risk: a timeout reported as a bare
// failure with no test named.
func TestAPackageThatFailedWithNoFailedTestPrintsItsPanic(t *testing.T) {
	t.Parallel()
	events := []shardEvent{
		{Action: "output", Package: "p", Output: "panic: test timed out after 4m0s\n"},
		{Action: "output", Package: "p", Output: "running tests:\n\tTestSlow (4m0s)\n"},
		{Action: "fail", Package: "p"},
	}
	report, red := shardVerdict("base", "Linux", shardRun{events: events, ok: false}, nil)
	if !red || !strings.Contains(report, "FAIL p") || !strings.Contains(report, "panic: test timed out") || !strings.Contains(report, "TestSlow") {
		t.Errorf("red %v, report %q", red, report)
	}
}

// TestCIShardReadsOnlyGoTestEvents: a line that is no event, or a JSON line with no action, is
// left out, so a build's text between events does not stop the count.
// Planted failure: a plain text line between two events. Risk: one stray line hiding a shard's
// results.
func TestCIShardReadsOnlyGoTestEvents(t *testing.T) {
	t.Parallel()
	got := readShardEvents(strings.NewReader("{\"Action\":\"pass\",\"Package\":\"p\",\"Test\":\"TestA\"}\nbuilding...\n{}\n{\"Action\":\"fail\",\"Package\":\"p\",\"Test\":\"TestB\"}\n"))
	if len(got) != 2 || got[0].Test != "TestA" || got[1].Action != "fail" {
		t.Errorf("read %+v; want the two events", got)
	}
}

// FuzzReadShardEvents holds readShardEvents to any input: it never panics, and each event it keeps
// has an action.
func FuzzReadShardEvents(f *testing.F) {
	for _, seed := range []string{
		"{\"Action\":\"pass\",\"Package\":\"p\",\"Test\":\"T\"}\n", "building\n{}\n", "{\"Action\":3}", "{", "", "\n\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, e := range readShardEvents(bytes.NewReader(data)) {
			if e.Action == "" {
				t.Fatalf("readShardEvents(%q) kept an event with no action", data)
			}
		}
	})
}

func slicesClone(e []shardEvent) []shardEvent { return append([]shardEvent(nil), e...) }

// TestAShardExcusesTheSkipsItsMountNamespaceRunPasses: a skip the rerun in a mount namespace passed is
// excused and counted; one the rerun did not pass, or a rerun that failed, is red; and with no rerun
// the skip stays red. Planted failure: each of those, one a case. Risk: the nosuid and noexec trust
// tests skip in every shard and run nowhere, a security check that never ran.
func TestAShardExcusesTheSkipsItsMountNamespaceRunPasses(t *testing.T) {
	t.Parallel()
	plain := append(shardEventsOf("p", "TestOk", "fine", "pass"), shardEventsOf("p", "TestADiskIsBound", "not in a mount namespace this process may mount in", "skip")...)
	cases := []struct {
		name   string
		mounts *shardRun
		red    bool
		want   string
	}{
		{"the rerun passes it", &shardRun{events: shardEventsOf("p", "TestADiskIsBound", "ran", "pass"), ok: true}, false, "1 of them run in a mount namespace"},
		{"the rerun skips it again", &shardRun{events: shardEventsOf("p", "TestADiskIsBound", "no", "skip"), ok: true}, true, "0 of them run in a mount namespace"},
		{"the rerun fails it", &shardRun{events: shardEventsOf("p", "TestADiskIsBound", "no", "fail"), ok: false}, true, "run in a mount namespace"},
		{"the rerun ended with no test of its own failed", &shardRun{events: shardEventsOf("p", "TestADiskIsBound", "ran", "pass"), ok: false}, true, "1 of them run in a mount namespace"},
		{"no rerun", nil, true, "1 skipped, 0 of them for another system"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			report, red := shardVerdict("base", "Linux", shardRun{events: plain, ok: true, mounts: c.mounts}, nil)
			if red != c.red || !strings.Contains(report, c.want) {
				t.Errorf("red %v, report %q; want red %v and %q in it", red, report, c.red, c.want)
			}
		})
	}
}

// TestTheMountNamespaceRerunNamesItsPackagesByShard: base reruns every package that calls Bind but the
// root internal and the journeys, internal-b the root internal alone, and no other shard any; the
// search's output is read as folders, once each.
// Planted failure: a shard that reruns another's packages. Risk: a package rerun twice, or none.
func TestTheMountNamespaceRerunNamesItsPackagesByShard(t *testing.T) {
	t.Parallel()
	found := mountDirs("internal/a_test.go\ninternal/trust/b_test.go\ninternal/trust/c_test.go\ninternal/journeys/j_test.go\n")
	if got := strings.Join(found, " "); got != "internal internal/journeys internal/trust" {
		t.Fatalf("mountDirs = %q", got)
	}
	for shard, want := range map[string]string{
		shardBase:      "internal/trust",
		shardInternalB: "internal",
		shardRace:      "",
		shardInternalA: "",
	} {
		if got := strings.Join(mountPackages(shard, found), " "); got != want {
			t.Errorf("shard %s reruns %q, want %q", shard, got, want)
		}
	}
}
