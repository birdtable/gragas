package journeys

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// What a kill during a command's own read leaves: a read's run, which keeps no
// file, so a reading command passes over it and the next run of the command
// rolls it back. A run that writes is held to the refusal as before.

// A listedRun is one run as journal list --json lists it.
type listedRun struct {
	Run   string   `json:"run"`
	State string   `json:"state"`
	Plan  string   `json:"plan"`
	Files []string `json:"files"`
}

// openOf is the runs of listed with no close.
func openOf(listed []listedRun) []listedRun {
	return slices.DeleteFunc(slices.Clone(listed), func(run listedRun) bool { return run.State != "open" })
}

// readsRun is whether open is one run and it is a read's: named as a read, no
// file kept and no plan. All three, since a writing run that has not yet
// touched a file keeps none either.
func readsRun(open []listedRun) bool {
	return len(open) == 1 && strings.HasPrefix(open[0].Run, "read-") && len(open[0].Files) == 0 && open[0].Plan == ""
}

// judgeReader is what is wrong with what a reading command answered, read,
// over a root whose journal holds the runs open, none when it holds (A37,
// architecture 5.2). Stopped with its lock still held (stage "held"), the run
// is running now, and the reader ends busy (exit 3) and names no recovery.
// Killed, a lone read's run is passed over: the reader reads the root. Any
// other was interrupted, and the reader ends not ready (exit 4), naming the
// first run and journal recover.
func judgeReader(stage string, open []listedRun, read result) []string {
	var held []string
	for _, run := range open {
		held = append(held, run.Run)
	}
	said := read.stdout + read.stderr
	code, word, next, want := 4, "not ready", "gragas journal recover --apply", "not ready naming the run and journal recover"
	switch {
	case stage == "held":
		code, word, next, want = 3, "busy", "wait for the other run to end", "busy naming the run, and to wait"
	case readsRun(open):
		if read.code == 0 {
			return nil
		}
		return []string{fmt.Sprintf("%s with a read's run %v open, gragas %s exited %d; want it read\n%s", stage, held, reader, read.code, said)}
	}
	if read.code == code && strings.Contains(said, word) && strings.Contains(said, held[0]) && strings.Contains(said, next) {
		return nil
	}
	return []string{fmt.Sprintf("%s with %v open, gragas %s exited %d; want %s\n%s", stage, held, reader, read.code, want, said)}
}

// A nextRun is a command line run over a root a killed read left, the code it
// exits and the end it leaves the root at.
type nextRun struct {
	line []string
	code int
	want string
}

// judgeNext is what is wrong after next ran, answering res, over a root a
// killed read left with the run dead open: it exits next's code, dead is rolled
// back, no run is open and the root's end, end, is next's.
func judgeNext(next nextRun, res result, dead string, listed []listedRun, end string) []string {
	line, code, want := next.line, next.code, next.want
	var bad []string
	if res.code != code {
		bad = append(bad, fmt.Sprintf("gragas %v over the dead read's run %s exited %d, want %d\n%s%s", line, dead, res.code, code, res.stdout, res.stderr))
	}
	if !slices.ContainsFunc(listed, func(run listedRun) bool { return run.Run == dead && run.State == "rolled back" }) {
		bad = append(bad, fmt.Sprintf("gragas %v did not roll the dead read's run %s back: %+v", line, dead, listed))
	}
	if open := openOf(listed); len(open) > 0 {
		bad = append(bad, fmt.Sprintf("gragas %v left %+v open", line, open))
	}
	if end != want {
		bad = append(bad, fmt.Sprintf("gragas %v left the root %s, want it %s the command", line, end, want))
	}
	return bad
}

// nextClears is what is wrong with the next run of w's command over a root
// killed at boundary at inside its read, with no journal recover between:
// with --apply it ends done (0) and leaves the root as the whole run does, and
// without it, a dry run with something to write, it ends declined (6) and the
// root stays as it was before. Each has a root of its own, killed the same way.
func nextClears(t *testing.T, w workload, whole whole, at int, stage string) []string {
	t.Helper()
	dry := slices.DeleteFunc(slices.Clone(w.Args), func(arg string) bool { return arg == "--apply" })
	var bad []string
	for _, next := range []nextRun{{w.Args, 0, "after"}, {dry, 6, "before"}} {
		r := seeded(t, w)
		r.killAt(t, at, stage, "", w.Args...)
		open := openOf(r.runs(t))
		if !readsRun(open) {
			bad = append(bad, fmt.Sprintf("the same kill left %+v open, not one read's run", open))
			continue
		}
		// The child's clock stands still and a read's run is named by it and
		// the tool, so the next run takes a second later than the child's own.
		res := r.runTo(t, []string{"-at", "1794132001"}, next.line...)
		bad = append(bad, judgeNext(next, res, open[0].Run, r.runs(t), endState(r.snapshot(t), whole))...)
	}
	return bad
}

// TestTheCrashJudgesOfAnOpenRunGoRedOnTheirPlants: judgeReader and judgeNext
// over planted answers, each beside a control. Risk: a judge that lets a
// reader pass a run that writes, or that passes whatever comes.
func TestTheCrashJudgesOfAnOpenRunGoRedOnTheirPlants(t *testing.T) {
	t.Parallel()
	read := listedRun{Run: "read-1-ab", State: "open"}
	write := listedRun{Run: "prove-1-ab", State: "open"}
	kept, planned := read, read
	kept.Files, planned.Plan = []string{"a"}, "ab"
	passed := result{code: 0}
	refused := func(run string) result {
		return result{code: 4, stdout: "not ready: " + run + ": gragas journal recover --apply"}
	}
	for _, tc := range []struct {
		name string
		open []listedRun
		read result
		red  bool
	}{
		{"a writing run refused", []listedRun{write}, refused(write.Run), false},
		{"a writing run passed over", []listedRun{write}, passed, true},
		{"a read's run passed over", []listedRun{read}, passed, false},
		{"a read's run refused", []listedRun{read}, refused(read.Run), true},
		{"a run that kept a file passed over", []listedRun{kept}, passed, true},
		{"a run with a plan passed over", []listedRun{planned}, passed, true},
		{"two runs passed over", []listedRun{read, write}, passed, true},
	} {
		if bad := judgeReader("after-intent", tc.open, tc.read); (len(bad) > 0) != tc.red {
			t.Errorf("%s: judged %q, want red %t", tc.name, bad, tc.red)
		}
	}
	rolled := []listedRun{{Run: read.Run, State: "rolled back"}}
	declined := result{code: 6}
	apply := nextRun{[]string{"prove", "--apply"}, 0, "after"}
	dry := nextRun{[]string{"prove"}, 6, "before"}
	for _, tc := range []struct {
		name   string
		next   nextRun
		res    result
		listed []listedRun
		end    string
		red    bool
	}{
		{"applied", apply, passed, rolled, "after", false},
		{"applied, ended declined", apply, declined, rolled, "after", true},
		{"a dry run declined", dry, declined, rolled, "before", false},
		{"a dry run ended done", dry, passed, rolled, "before", true},
		{"still open", dry, declined, []listedRun{read}, "before", true},
		{"gone from the journal", dry, declined, nil, "before", true},
		{"another run left open", dry, declined, append(slices.Clone(rolled), write), "before", true},
		{"the root moved", dry, declined, rolled, "after", true},
	} {
		if bad := judgeNext(tc.next, tc.res, read.Run, tc.listed, tc.end); (len(bad) > 0) != tc.red {
			t.Errorf("%s: judged %q, want red %t", tc.name, bad, tc.red)
		}
	}
}
