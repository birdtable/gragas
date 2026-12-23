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

// judgeNext is what is wrong after the command line ran, answering res, over a
// root a killed read left with the run dead open: it ends done, dead is rolled
// back, no run is open and the root's end, end, is want.
func judgeNext(line []string, res result, dead string, listed []listedRun, end, want string) []string {
	var bad []string
	if res.code != 0 {
		bad = append(bad, fmt.Sprintf("gragas %v over the dead read's run %s exited %d\n%s%s", line, dead, res.code, res.stdout, res.stderr))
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
// with --apply it ends as the whole run does, and without it the root stays
// as it was before. Each has a root of its own, killed the same way.
func nextClears(t *testing.T, w workload, whole whole, at int, stage string) []string {
	t.Helper()
	dry := slices.DeleteFunc(slices.Clone(w.Args), func(arg string) bool { return arg == "--apply" })
	var bad []string
	for _, next := range []struct {
		line []string
		want string
	}{{w.Args, "after"}, {dry, "before"}} {
		r := seeded(t, w)
		r.killAt(t, at, stage, "", w.Args...)
		open := openOf(r.runs(t))
		if !readsRun(open) {
			bad = append(bad, fmt.Sprintf("the same kill left %+v open, not one read's run", open))
			continue
		}
		res := r.runTo(t, nil, next.line...)
		bad = append(bad, judgeNext(next.line, res, open[0].Run, r.runs(t), endState(r.snapshot(t), whole), next.want)...)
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
	for _, tc := range []struct {
		name   string
		res    result
		listed []listedRun
		end    string
		red    bool
	}{
		{"rolled back", passed, rolled, "before", false},
		{"still open", passed, []listedRun{read}, "before", true},
		{"gone from the journal", passed, nil, "before", true},
		{"another run left open", passed, append(slices.Clone(rolled), write), "before", true},
		{"the command failed", result{code: 4}, rolled, "before", true},
		{"the root moved", passed, rolled, "after", true},
	} {
		if bad := judgeNext([]string{"prove"}, tc.res, read.Run, tc.listed, tc.end, "before"); (len(bad) > 0) != tc.red {
			t.Errorf("%s: judged %q, want red %t", tc.name, bad, tc.red)
		}
	}
}
