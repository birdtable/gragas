package internal

import (
	"strings"
	"testing"
)

// raceCall is the go-lib or go-nightly call of a workflow: the one job whose uses names the shared workflow lib, and the
// keys it is given.
func raceCall(t *testing.T, doc, lib string) (with map[string]string, calls int) {
	t.Helper()
	var f callerFile
	ciDocInto(t, doc, &f)
	for _, j := range f.Jobs {
		if strings.Contains(j.Uses, "/"+lib+"@") {
			calls++
			with = j.With
		}
	}
	return with, calls
}

// drainRaceProblems is what is wrong with the go-lib call of test.yml, doc, as the drain's job set: it has one call, the
// call gives race: off, so go-lib plans no race job (and no unit job under -race, which `legs` would add), and it gives
// no race-file, which only a race job reads.
func drainRaceProblems(t *testing.T, doc string) (out []string) {
	t.Helper()
	with, calls := raceCall(t, doc, "go-lib.yml")
	if calls != 1 {
		return []string{"the workflow holds " + itoa(calls) + " go-lib calls, want the one"}
	}
	if got, ok := with["race"]; !ok {
		out = append(out, "the call gives no race, so go-lib's default, linux, runs a race job on a drain")
	} else if got != "off" {
		out = append(out, "the call gives race: "+got+", want off: the race run is the nightly's")
	}
	if _, ok := with["race-file"]; ok {
		out = append(out, "the call gives a race-file, which only a race job reads")
	}
	return out
}

// TestTheDrainsJobSetHasNoRaceJob holds the go-lib call of test.yml, the one call a drain, a pull request labelled ci:full
// and the merge queue run, to race: off with no race-file, so no race job is in the drain's job set. Planted failure: the
// input deleted (go-lib's default is linux), set to linux, all or legs, or a race-file given beside off, or a second
// go-lib call. Risk: a race run of every package back in the proof of each landing, minutes the night already holds.
func TestTheDrainsJobSetHasNoRaceJob(t *testing.T) {
	if got := drainRaceProblems(t, read(t, ".github/workflows/test.yml")); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	const pin = "@0123456789abcdef0123456789abcdef01234567"
	call := func(with string) string {
		return "jobs:\n  ci:\n    uses: o/ci/.github/workflows/go-lib.yml" + pin + "\n    with:\n      extra-checks: '[]'\n" + with
	}
	if got := drainRaceProblems(t, call("      race: 'off'\n")); len(got) != 0 {
		t.Errorf("a sound drain call is judged unsound: %v", got)
	}
	for name, tc := range map[string]struct{ doc, want string }{
		"race deleted":     {call(""), "go-lib's default"},
		"race linux":       {call("      race: linux\n"), "want off"},
		"race all":         {call("      race: all\n"), "want off"},
		"race legs":        {call("      race: legs\n"), "want off"},
		"a race-file":      {call("      race: 'off'\n      race-file: gate/race.txt\n"), "race-file"},
		"a second go-lib":  {call("      race: 'off'\n") + "  again:\n    uses: o/ci/.github/workflows/go-lib.yml" + pin + "\n    with:\n      race: linux\n", "2 go-lib calls"},
		"no go-lib at all": {"jobs:\n  ci:\n    runs-on: x\n", "0 go-lib calls"},
	} {
		if got := strings.Join(drainRaceProblems(t, tc.doc), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
}

// nightlyRaceProblems is what is wrong with the go-nightly call of long-runs.yml, doc, as the night's job set: the call of
// the job nightly gives race a value other than off, and the race-file that names the packages to race, which must be the
// file the gate keeps. One further go-nightly call may stand beside it, the scan's: that of the job scan, which runs by the
// input scan alone and gives race off (TestAScanDispatchRunsTheScanAndNothingElseRunsLess holds the rest of it). Its race is not the night's, so only the night's call is judged for it.
func nightlyRaceProblems(t *testing.T, doc string) (out []string) {
	t.Helper()
	var f callerFile
	ciDocInto(t, doc, &f)
	var with map[string]string
	var calls, night, scans int
	for id, j := range f.Jobs {
		if !strings.Contains(j.Uses, "/go-nightly.yml@") {
			continue
		}
		calls++
		switch {
		case id == "nightly":
			night++
			with = j.With
		case id == scanJob && j.If == "${{ inputs.scan }}" && j.With["race"] == "off":
			scans++
		}
	}
	if night != 1 || scans > 1 || calls != night+scans {
		return []string{"the workflow holds " + itoa(calls) + " go-nightly calls, want the night's, in the job nightly, and at most that of the job scan, which runs by the input scan alone with race off"}
	}
	switch with["race"] {
	case "linux", "all", "legs":
	case "":
		out = append(out, "the call gives no race, so the night's race run rests on go-nightly's default")
	default:
		out = append(out, "the call gives race: "+with["race"]+", which runs no race job at night")
	}
	if got := with["race-file"]; got != "gate/race.txt" {
		out = append(out, "the call gives race-file "+got+", want gate/race.txt")
	}
	return out
}

// TestTheNightlysJobSetHasARaceJob holds the go-nightly call of long-runs.yml to a race run over gate/race.txt, since the
// drain has none. Planted failure: race off, deleted or set to a word go-nightly does not read, and the race-file deleted
// or pointing elsewhere. Risk: a race run nobody runs, once the drain stops running it.
func TestTheNightlysJobSetHasARaceJob(t *testing.T) {
	if got := nightlyRaceProblems(t, read(t, ".github/workflows/long-runs.yml")); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	const pin = "@0123456789abcdef0123456789abcdef01234567"
	call := func(with string) string {
		return "jobs:\n  nightly:\n    uses: o/ci/.github/workflows/go-nightly.yml" + pin + "\n    with:\n" + with
	}
	if got := nightlyRaceProblems(t, call("      race: linux\n      race-file: gate/race.txt\n")); len(got) != 0 {
		t.Errorf("a sound night call is judged unsound: %v", got)
	}
	sound := call("      race: linux\n      race-file: gate/race.txt\n")
	scanCall := func(job, cond, race string) string {
		return "  " + job + ":\n" + cond + "    uses: o/ci/.github/workflows/go-nightly.yml" + pin + "\n    with:\n      race: " + race + "\n"
	}
	const onScan = "    if: ${{ inputs.scan }}\n"
	scan := scanCall("scan", onScan, "'off'")
	if got := nightlyRaceProblems(t, sound+scan); len(got) != 0 {
		t.Errorf("a night call beside a sound scan call is judged unsound: %v", got)
	}
	for name, tc := range map[string]struct{ doc, want string }{
		"a scan call with no if":        {sound + scanCall("scan", "", "'off'"), "2 go-nightly calls"},
		"a scan call with another if":   {sound + scanCall("scan", "    if: ${{ inputs.scan || always() }}\n", "'off'"), "2 go-nightly calls"},
		"a scan call with a race":       {sound + scanCall("scan", onScan, "linux"), "2 go-nightly calls"},
		"a scan call by another name":   {sound + scanCall("more", onScan, "'off'"), "2 go-nightly calls"},
		"a third call":                  {sound + scan + scanCall("more", "", "linux"), "3 go-nightly calls"},
		"a second scan call":            {sound + scan + scanCall("more", onScan, "'off'"), "3 go-nightly calls"},
		"the night off beside a scan":   {call("      race: 'off'\n      race-file: gate/race.txt\n") + scan, "no race job at night"},
		"the scan alone, with no night": {"jobs:\n" + scan, "1 go-nightly calls"},
		"race off":                      {call("      race: 'off'\n      race-file: gate/race.txt\n"), "no race job at night"},
		"race deleted":                  {call("      race-file: gate/race.txt\n"), "go-nightly's default"},
		"race misspelt":                 {call("      race: nightly\n      race-file: gate/race.txt\n"), "no race job at night"},
		"race-file gone":                {call("      race: linux\n"), "want gate/race.txt"},
		"race-file moved":               {call("      race: linux\n      race-file: gate/domains.txt\n"), "want gate/race.txt"},
		"no go-nightly":                 {"jobs:\n  nightly:\n    runs-on: x\n", "0 go-nightly calls"},
		"a second go-call":              {call("      race: linux\n      race-file: gate/race.txt\n") + "  more:\n    uses: o/ci/.github/workflows/go-nightly.yml" + pin + "\n", "2 go-nightly calls"},
	} {
		if got := strings.Join(nightlyRaceProblems(t, tc.doc), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
}

// treeProofProblems is what is wrong with the go-lib call of test.yml, doc, as one job set for every event that runs
// it: ci:full's pull request and a drain's are the one ci job, so their job sets are equal if no input of the call reads
// the event (an expression in a with value could give a drain and a labelled pull request different jobs) and the call
// is the only go-lib call.
func treeProofProblems(t *testing.T, doc string) (out []string) {
	t.Helper()
	with, calls := raceCall(t, doc, "go-lib.yml")
	if calls != 1 {
		return []string{"the workflow holds " + itoa(calls) + " go-lib calls, want the one"}
	}
	for k, v := range with {
		if strings.Contains(v, "${{") {
			out = append(out, "the input "+k+" is an expression, so a run's job set could depend on the event")
		}
	}
	return out
}

// TestTheTreeProofHoldsWithoutTheRaceJob holds the proof of a tree, that a labelled pull request's job set equals a
// drain's, now the race job is gone from both: test.yml has one go-lib call, and none of its inputs reads the event, so
// the ci job plans the same jobs for ci:full and for a drain, and the proved-tree artifact of either is the proof of the
// other. Planted failure: an input given an expression, and a second go-lib call. Risk: a labelled pull request proving
// less than a drain does, and a tree landed on it.
func TestTheTreeProofHoldsWithoutTheRaceJob(t *testing.T) {
	doc := read(t, ".github/workflows/test.yml")
	if got := treeProofProblems(t, doc); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	if got := drainRaceProblems(t, doc); len(got) != 0 {
		t.Errorf("the job set both events run holds a race job: %v", got)
	}
	const pin = "@0123456789abcdef0123456789abcdef01234567"
	call := "jobs:\n  ci:\n    uses: o/ci/.github/workflows/go-lib.yml" + pin + "\n    with:\n"
	if got := treeProofProblems(t, call+"      race: 'off'\n"); len(got) != 0 {
		t.Errorf("a sound call is judged unsound: %v", got)
	}
	for name, tc := range map[string]struct{ doc, want string }{
		"an input reads the event": {call + "      race: ${{ github.event_name == 'merge_group' && 'linux' || 'off' }}\n", "depend on the event"},
		"a second go-lib call":     {call + "      race: 'off'\n  again:\n    uses: o/ci/.github/workflows/go-lib.yml" + pin + "\n", "2 go-lib calls"},
	} {
		if got := strings.Join(treeProofProblems(t, tc.doc), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
}
