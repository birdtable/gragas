package internal

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// ciTimedJob is the part of a job that says how long it may run.
type ciTimedJob struct {
	Timeout ciMinutes `json:"timeout-minutes"`
	Uses    string    `json:"uses"`
}

// ciMinutes is a timeout as the workflow writes it: a whole number of minutes.
type ciMinutes string

func (n *ciMinutes) UnmarshalJSON(b []byte) error {
	*n = ciMinutes(strings.Trim(string(b), `"`))
	return nil
}

// ciTimeoutProblems names each job of a workflow that has no timeout-minutes, or one that is not a
// whole number of minutes between 1 and 360 (GitHub's own cap, and its default when none is set).
func ciTimeoutProblems(jobs map[string]ciTimedJob) []string {
	var out []string
	for id, j := range jobs {
		if j.Uses != "" {
			continue // a call of a reusable workflow takes no timeout; the called jobs hold theirs
		}
		switch n, err := strconv.Atoi(string(j.Timeout)); {
		case j.Timeout == "" || j.Timeout == "null":
			out = append(out, fmt.Sprintf("job %s has no timeout-minutes", id))
		case err != nil || n < 1 || n >= 360:
			out = append(out, fmt.Sprintf("job %s: timeout-minutes %q is not a whole number from 1 to 359", id, j.Timeout))
		}
	}
	slices.Sort(out)
	return out
}

// TestEveryJobOfTheWorkflowsHasATimeout holds that no job of the long-running workflows runs under GitHub's default of six hours: a hung test would hold a runner, and the
// run's verdict, that long.
func TestEveryJobOfTheWorkflowsHasATimeout(t *testing.T) {
	for _, path := range []string{".github/workflows/test.yml", ".github/workflows/release-tier.yml", ".github/workflows/long-runs.yml", ".github/workflows/flake-hunt.yml", ".github/workflows/fuzz-one.yml", ".github/workflows/pre-check.yml"} {
		var w struct {
			Jobs map[string]ciTimedJob `json:"jobs"`
		}
		workflowInto(t, path, &w)
		if len(w.Jobs) == 0 {
			t.Errorf("%s holds no job, so the guard reads nothing", path)
		}
		for _, p := range ciTimeoutProblems(w.Jobs) {
			t.Errorf("%s: %s", path, p)
		}
	}
}

// TestATimeoutGuardCatchesAJobWithoutOne plants the faults the guard reads for.
func TestATimeoutGuardCatchesAJobWithoutOne(t *testing.T) {
	for name, tc := range map[string]struct {
		jobs map[string]ciTimedJob
		want int
	}{
		"all set": {map[string]ciTimedJob{"a": {Timeout: "5"}, "b": {Timeout: "359"}}, 0},
		"none":    {map[string]ciTimedJob{"a": {Timeout: "5"}, "b": {Timeout: ""}}, 1},
		"zero":    {map[string]ciTimedJob{"a": {Timeout: "0"}}, 1},
		"default": {map[string]ciTimedJob{"a": {Timeout: "360"}}, 1},
		"an expr": {map[string]ciTimedJob{"a": {Timeout: "${{ x }}"}}, 1},
		"a call":  {map[string]ciTimedJob{"a": {Uses: "o/r/.github/workflows/x.yml@v1"}}, 0},
	} {
		if got := ciTimeoutProblems(tc.jobs); len(got) != tc.want {
			t.Errorf("%s: %d problems %v, want %d", name, len(got), got, tc.want)
		}
	}
}
