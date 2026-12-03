package internal

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// testWorkflow is the parts of .github/workflows/test.yml that decide which legs run: the test
// job's matrix, landing's condition and the verdict's FULL.
type testWorkflow struct {
	Jobs struct {
		Test struct {
			Strategy struct {
				Matrix struct {
					OS string `yaml:"os"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
		} `yaml:"test"`
		Landing struct {
			If string `yaml:"if"`
		} `yaml:"landing"`
		Verdict struct {
			Steps []struct {
				Env map[string]string `yaml:"env"`
				Run string            `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"verdict"`
	} `yaml:"jobs"`
}

// ciEvent is what a run's condition reads: the event, a pull request's head branch and its labels.
type ciEvent struct {
	name    string
	event   string
	headRef string
	labels  []string
}

// fullOf evaluates cond, a GitHub expression of terms joined by ||, each one of three shapes the
// workflow uses, against e. A term of another shape fails the test, so the condition cannot grow a
// clause this test does not read.
func fullOf(t *testing.T, cond string, e ciEvent) bool {
	t.Helper()
	notEvent := regexp.MustCompile(`^github\.event_name != '([^']+)'$`)
	headPrefix := regexp.MustCompile(`^startsWith\(github\.head_ref, '([^']+)'\)$`)
	label := regexp.MustCompile(`^contains\(github\.event\.pull_request\.labels\.\*\.name, '([^']+)'\)$`)
	full := false
	for term := range strings.SplitSeq(cond, " || ") {
		term = strings.TrimSpace(term)
		switch {
		case notEvent.MatchString(term):
			full = full || e.event != notEvent.FindStringSubmatch(term)[1]
		case headPrefix.MatchString(term):
			full = full || (e.event == "pull_request" && strings.HasPrefix(e.headRef, headPrefix.FindStringSubmatch(term)[1]))
		case label.MatchString(term):
			full = full || (e.event == "pull_request" && slices.Contains(e.labels, label.FindStringSubmatch(term)[1]))
		default:
			t.Fatalf("the full-matrix condition has a term this test does not read: %q", term)
		}
	}
	return full
}

// legsOf is the matrix's legs for e: the expression fromJSON((cond) && 'full' || 'light').
func legsOf(t *testing.T, matrix, cond string, e ciEvent) []string {
	t.Helper()
	m := regexp.MustCompile(`^\$\{\{ fromJSON\(\((.+)\) && '(\[[^']+\])' \|\| '(\[[^']+\])'\) \}\}$`).FindStringSubmatch(matrix)
	if m == nil || m[1] != cond {
		t.Fatalf("the test job's matrix is not fromJSON((FULL) && 'full' || 'light') over the verdict's FULL:\n%s", matrix)
	}
	list := m[3]
	if fullOf(t, cond, e) {
		list = m[2]
	}
	var legs []string
	if err := json.Unmarshal([]byte(list), &legs); err != nil {
		t.Fatalf("the matrix list %s: %v", list, err)
	}
	return legs
}

// TestTheTestWorkflowRunsEveryLegOnADrainAndTheUbuntuLegOnABuilderBranch: a push to main, a tag,
// a drain-* pull request and a builder's pull request labelled full-matrix get the four legs, and
// landing on the pull requests; a builder's pull request, one from a branch that has drain- inside
// its name and not at its start among them, gets the ubuntu leg alone and no landing. The matrix,
// landing and the verdict read one condition, written the same in each. Planted failure: the same
// condition with its drain- term taken out gives a drain head the ubuntu leg alone, and the test
// says so. Risk: a drain or main that lands proved on Linux alone, or a builder's pull request that
// still holds three hosted pools for legs its drain runs again.
func TestTheTestWorkflowRunsEveryLegOnADrainAndTheUbuntuLegOnABuilderBranch(t *testing.T) {
	t.Parallel()
	var w testWorkflow
	if err := yaml.Unmarshal([]byte(read(t, ".github/workflows/test.yml")), &w); err != nil {
		t.Fatal(err)
	}
	if len(w.Jobs.Verdict.Steps) != 1 {
		t.Fatalf("the verdict has %d steps, want 1", len(w.Jobs.Verdict.Steps))
	}
	step := w.Jobs.Verdict.Steps[0]
	cond, ok := strings.CutPrefix(step.Env["FULL"], "${{ ")
	cond, ok2 := strings.CutSuffix(cond, " }}")
	if !ok || !ok2 || cond == "" {
		t.Fatalf("the verdict's FULL is not one expression: %q", step.Env["FULL"])
	}
	if want := "${{ github.event_name == 'pull_request' && (" + cond + ") }}"; w.Jobs.Landing.If != want {
		t.Errorf("landing's condition is\n%s\nwant\n%s", w.Jobs.Landing.If, want)
	}
	for _, s := range []string{`"$FULL" != true`, "not run: builder branch"} {
		if !strings.Contains(step.Run, s) {
			t.Errorf("the verdict's script does not read %q", s)
		}
	}
	all := []string{"ubuntu-latest", "windows-latest", "macos-latest", "macos-26-intel"}
	light := []string{"ubuntu-latest"}
	drain := ciEvent{"drain pull request", "pull_request", "drain-3dec-3", nil}
	for _, tc := range []struct {
		e       ciEvent
		legs    []string
		landing bool
	}{
		{ciEvent{"push to main", "push", "", nil}, all, false},
		{ciEvent{"tag", "push", "", nil}, all, false},
		{drain, all, true},
		{ciEvent{"builder labelled full-matrix", "pull_request", "windows-forward", []string{"gate", "full-matrix"}}, all, true},
		{ciEvent{"builder", "pull_request", "195-link-journey", []string{"gate"}}, light, false},
		{ciEvent{"builder with drain- inside its name", "pull_request", "fix-drain-3dec-3", nil}, light, false},
	} {
		if got := legsOf(t, w.Jobs.Test.Strategy.Matrix.OS, cond, tc.e); !slices.Equal(got, tc.legs) {
			t.Errorf("%s: legs %q, want %q", tc.e.name, got, tc.legs)
		}
		if got := tc.e.event == "pull_request" && fullOf(t, cond, tc.e); got != tc.landing {
			t.Errorf("%s: landing %v, want %v", tc.e.name, got, tc.landing)
		}
	}
	planted := strings.Replace(cond, " || startsWith(github.head_ref, 'drain-')", "", 1)
	if planted == cond {
		t.Fatalf("the condition has no drain- term to plant its absence: %q", cond)
	}
	if fullOf(t, planted, drain) {
		t.Errorf("with the drain- term taken out, a drain head still gets every leg: the test reads nothing")
	}
}

// concurrencyOf is the concurrency block of the workflow at path.
func concurrencyOf(t *testing.T, path string) (group, cancel string) {
	t.Helper()
	var w struct {
		Concurrency struct {
			Group  string `yaml:"group"`
			Cancel string `yaml:"cancel-in-progress"`
		} `yaml:"concurrency"`
	}
	if err := yaml.Unmarshal([]byte(read(t, path)), &w); err != nil {
		t.Fatal(err)
	}
	return w.Concurrency.Group, w.Concurrency.Cancel
}

// cancelOf evaluates cancel, one GitHub expression of terms joined by &&, each an event test or a
// negated head-branch prefix, against e. A term of another shape fails the test, so the condition
// cannot grow a clause this test does not read.
func cancelOf(t *testing.T, cancel string, e ciEvent) bool {
	t.Helper()
	cond, ok := strings.CutPrefix(cancel, "${{ ")
	cond, ok2 := strings.CutSuffix(cond, " }}")
	if !ok || !ok2 || cond == "" {
		t.Fatalf("cancel-in-progress is not one expression: %q", cancel)
	}
	isEvent := regexp.MustCompile(`^github\.event_name == '([^']+)'$`)
	notHead := regexp.MustCompile(`^!startsWith\(github\.head_ref, '([^']+)'\)$`)
	on := true
	for term := range strings.SplitSeq(cond, " && ") {
		switch term = strings.TrimSpace(term); {
		case isEvent.MatchString(term):
			on = on && e.event == isEvent.FindStringSubmatch(term)[1]
		case notHead.MatchString(term):
			on = on && !strings.HasPrefix(e.headRef, notHead.FindStringSubmatch(term)[1])
		default:
			t.Fatalf("cancel-in-progress has a term this test does not read: %q", term)
		}
	}
	return on
}

// TestOnlyABuildersPullRequestCancelsItsSupersededRun: in test.yml and public-text.yml, a newer
// push to a builder's pull request cancels the run it supersedes, and a drain-* head, a push to
// main and a tag never cancel. public-text.yml has a group, one to a ref. Planted failure: the
// condition with its drain- term taken out, test.yml's before this test, cancels a drain head's
// run, and the test says so. Risk: a drain's proof cancelled by its own next push, main's baseline
// cut short, or stale public-text runs that hold the runner pool.
func TestOnlyABuildersPullRequestCancelsItsSupersededRun(t *testing.T) {
	t.Parallel()
	drain := ciEvent{"drain pull request", "pull_request", "drain-3dec-3", nil}
	for _, path := range []string{".github/workflows/test.yml", ".github/workflows/public-text.yml"} {
		group, cancel := concurrencyOf(t, path)
		if group == "" {
			t.Errorf("%s has no concurrency group", path)
		}
		for _, tc := range []struct {
			e      ciEvent
			cancel bool
		}{
			{ciEvent{"push to main", "push", "", nil}, false},
			{ciEvent{"tag", "push", "", nil}, false},
			{drain, false},
			{ciEvent{"builder", "pull_request", "195-link-journey", []string{"gate"}}, true},
			{ciEvent{"builder with drain- inside its name", "pull_request", "fix-drain-3dec-3", nil}, true},
		} {
			if got := cancelOf(t, cancel, tc.e); got != tc.cancel {
				t.Errorf("%s: %s cancels %v, want %v", path, tc.e.name, got, tc.cancel)
			}
		}
		planted := strings.Replace(cancel, " && !startsWith(github.head_ref, 'drain-')", "", 1)
		if planted == cancel {
			t.Fatalf("%s: cancel-in-progress has no drain- term to plant its absence: %q", path, cancel)
		}
		if !cancelOf(t, planted, drain) {
			t.Errorf("%s: with the drain- term taken out, a drain head is still not cancelled: the test reads nothing", path)
		}
	}
	if group, _ := concurrencyOf(t, ".github/workflows/public-text.yml"); group != "public-text-${{ github.ref }}" {
		t.Errorf("public-text.yml's group is %q, want one to a ref", group)
	}
}
