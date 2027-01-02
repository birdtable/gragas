package internal

import (
	"strings"
	"testing"
)

// standingTimeProblems is what would leave TestTheStandingQueries of cmd/gragas
// with no run that asks for its time: under -race it takes a test's own limit,
// so the product's limit is asked by the unit jobs alone, those of the go-lib
// call of test.yml, doc, and of the go-nightly call of long-runs.yml, night.
// Each takes its packages from gate/domains.txt, which another test holds to
// every package.
func standingTimeProblems(t *testing.T, doc, night string) (out []string) {
	t.Helper()
	for lib, text := range map[string]string{"go-lib.yml": doc, "go-nightly.yml": night} {
		with, calls := raceCall(t, text, lib)
		if calls != 1 {
			out = append(out, "the workflow holds "+itoa(calls)+" "+lib+" calls, want the one")
			continue
		}
		if got := with["domains-file"]; got != "gate/domains.txt" {
			out = append(out, lib+": the call gives domains-file "+got+", want gate/domains.txt")
		}
		if got, ok := with["unit"]; ok && got != "true" {
			out = append(out, lib+": the call gives unit: "+got+", so no unit job runs the test without -race")
		}
	}
	return out
}

// TestTheStandingQueriesAreTimedByARunWithoutRace holds the two calls whose unit
// jobs run TestTheStandingQueries without -race. Planted failure: unit jobs off,
// another domains file, and no call. Risk: the product's limit on the queries
// that judge standing is asked nowhere.
func TestTheStandingQueriesAreTimedByARunWithoutRace(t *testing.T) {
	t.Parallel()
	if got := standingTimeProblems(t, read(t, testWorkflowFile), read(t, longRunsFile)); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	call := func(lib, with string) string {
		return "jobs:\n  a:\n    uses: o/ci/.github/workflows/" + lib + "@x\n    with:\n" + with
	}
	const domains = "      domains-file: gate/domains.txt\n"
	lib, night := call("go-lib.yml", domains), call("go-nightly.yml", domains)
	if got := standingTimeProblems(t, lib, night); len(got) != 0 {
		t.Errorf("sound calls are judged unsound: %v", got)
	}
	for name, tc := range map[string]struct{ doc, night, want string }{
		"unit jobs off":      {call("go-lib.yml", domains+"      unit: false\n"), night, "unit: false"},
		"no go-lib call":     {"jobs:\n  a:\n    runs-on: x\n", night, "0 go-lib.yml calls"},
		"no go-nightly call": {lib, "jobs:\n  a:\n    runs-on: x\n", "0 go-nightly.yml calls"},
		"another domains":    {lib, call("go-nightly.yml", "      domains-file: gate/other.txt\n"), "want gate/domains.txt"},
	} {
		if got := strings.Join(standingTimeProblems(t, tc.doc, tc.night), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
}
