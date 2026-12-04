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

// ciBaselineProblems is what test.yml's baseline and the legs' verdict do that the baseline's rules
// forbid: a baseline without actions: read; a step that holds the token and builds or runs anything
// from the tree; a leg that holds actions; a leg whose go test step ends the job on its own, or whose
// counts step does not ask gragas-dev test-reds.
func ciBaselineProblems(t *testing.T, doc string) []string {
	t.Helper()
	var w struct {
		Jobs map[string]struct {
			Permissions map[string]string `json:"permissions"`
			Steps       []struct {
				Name            string  `json:"name"`
				ID              string  `json:"id"`
				ContinueOnError bool    `json:"continue-on-error"`
				Env             ciTexts `json:"env"`
				Run             string  `json:"run"`
			} `json:"steps"`
		} `json:"jobs"`
	}
	ciDocInto(t, doc, &w)
	var bad []string
	b := w.Jobs["baseline"]
	if b.Permissions["actions"] != "read" {
		bad = append(bad, "the baseline job does not hold actions: read")
	}
	if _, ok := w.Jobs["test"].Permissions["actions"]; ok {
		bad = append(bad, "the test job holds actions")
	}
	for _, s := range b.Steps {
		_, token := s.Env["GH_TOKEN"]
		if token && (strings.Contains(s.Run, "go build") || strings.Contains(s.Run, "go run")) {
			bad = append(bad, "the baseline's step "+s.Name+" holds the token and builds from the tree")
		}
		if token && !strings.Contains(s.Run, "gragas-dev\" baseline") {
			bad = append(bad, "the baseline's step "+s.Name+" holds the token and is not gragas-dev baseline")
		}
	}
	for _, s := range w.Jobs["test"].Steps {
		if s.ID == "test" && !s.ContinueOnError {
			bad = append(bad, "the go test step ends the job by itself, so no red can be excused")
		}
		if s.Name == "test counts" {
			if !strings.Contains(s.Run, "gragas-dev test-reds") || !strings.Contains(s.Run, "known on main") {
				bad = append(bad, "the test counts step does not judge the reds with gragas-dev test-reds and print the known ones")
			}
			if strings.Contains(s.Run, "$TEST_OUTCOME\" != success ] || [ \"$failed\"") {
				bad = append(bad, "the test counts step is red on go test's own outcome, so no red can be excused")
			}
		}
	}
	return bad
}

// TestTheBaselineTokenIsNeverOnABuildStep holds the baseline's rules (the token is never on a step that builds or runs from the tree; the known-reds step runs the built gragas-dev with a read-only token) and plants each fault.
func TestTheBaselineTokenIsNeverOnABuildStep(t *testing.T) {
	doc := read(t, ".github/workflows/test.yml")
	if bad := ciBaselineProblems(t, doc); len(bad) != 0 {
		t.Errorf("test.yml:\n%s", strings.Join(bad, "\n"))
	}
	for name, tc := range map[string]struct{ from, to, want string }{
		"no actions":          {"  baseline:\n    runs-on: ubuntu-latest\n    timeout-minutes: 3\n    permissions:\n      contents: read\n      actions: read\n", "  baseline:\n    runs-on: ubuntu-latest\n    timeout-minutes: 3\n    permissions:\n      contents: read\n", "does not hold actions: read"},
		"the leg ends itself": {"        id: test\n        continue-on-error: true\n", "        id: test\n", "ends the job by itself"},
		"no test-reds":        {"gragas-dev test-reds", "gragas-dev nothing", "test-reds"},
	} {
		planted := strings.Replace(doc, tc.from, tc.to, 1)
		if planted == doc {
			t.Fatalf("%s: test.yml has no %q to plant on", name, tc.from)
		}
		if bad := strings.Join(ciBaselineProblems(t, planted), "\n"); !strings.Contains(bad, tc.want) {
			t.Errorf("%s: the check says\n%s\nwant it to name %q", name, bad, tc.want)
		}
	}
}
