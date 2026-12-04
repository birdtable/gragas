package internal

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// preCheckStep is a step of pre-check.yml, as the checks below read it.
type preCheckStep struct {
	Name string            `json:"name"`
	Uses string            `json:"uses"`
	With map[string]any    `json:"with"`
	Env  map[string]string `json:"env"`
	Run  string            `json:"run"`
}

// preCheckJob is a job of pre-check.yml, as the checks below read it.
type preCheckJob struct {
	Permissions map[string]string `json:"permissions"`
	Steps       []preCheckStep    `json:"steps"`
}

// preCheckWorkflow is pre-check.yml, as the checks below read it.
type preCheckWorkflow struct {
	Permissions map[string]string      `json:"permissions"`
	Jobs        map[string]preCheckJob `json:"jobs"`
}

// preCheckOf reads text as GitHub reads a workflow (ParseTextKeys), then through its JSON into a preCheckWorkflow.
func preCheckOf(t *testing.T, text string) preCheckWorkflow {
	t.Helper()
	doc, err := ordered.ParseTextKeys([]byte(text))
	if err != nil {
		t.Fatalf("pre-check.yml: %v", err)
	}
	var w preCheckWorkflow
	if err := json.Unmarshal([]byte(ordered.JSON(doc, 0)), &w); err != nil {
		t.Fatalf("pre-check.yml: %v", err)
	}
	return w
}

// preCheckPin is a step of pre-check.yml that pins a head to its reviewed sha: the env it must be given, and the
// text its run must hold.
type preCheckPin struct {
	job, step string
	env       map[string]string
	holds     []string
}

// preCheckPins are the steps that keep unreviewed code off the runner: the heads job refuses a word that is not
// N@sha with a full sha, a pull request whose head is in another repository, and one whose head is not that sha
// now; the check job refuses unless refs/pull/N/head is that sha at checkout, and merges the sha, not the ref.
func preCheckPins() []preCheckPin {
	return []preCheckPin{
		{"heads", "list", map[string]string{"HEADS": "${{ inputs.heads }}", "REPO": "${{ github.repository }}"}, []string{
			`if ! [[ "$w" =~ ^([1-9][0-9]{0,6})@([0-9a-f]{40})$ ]]; then`,
			`.head.repo.full_name // ""`,
			`if [ "$repo" != "$REPO" ]; then`,
			`if [ "$head" != "$sha" ]; then`,
		}},
		{"check", "fetch", map[string]string{"PR": "${{ matrix.head.pr }}", "SHA": "${{ matrix.head.sha }}"}, []string{
			`got="$(git rev-parse "refs/remotes/pull/$PR")"`,
			`if [ "$got" != "$SHA" ]; then`,
		}},
		{"check", "merge", map[string]string{"SHA": "${{ matrix.head.sha }}"}, []string{`merge --no-ff --no-edit "$SHA"`}},
	}
}

// preCheckPinProblems names each pin of preCheckPins that w's step does not hold.
func preCheckPinProblems(w preCheckWorkflow) []string {
	var out []string
	for _, p := range preCheckPins() {
		s, ok := preCheckStepNamed(w.Jobs[p.job], p.step)
		if !ok {
			out = append(out, fmt.Sprintf("pre-check's %s job has no %s step", p.job, p.step))
			continue
		}
		for k, v := range p.env {
			if s.Env[k] != v {
				out = append(out, fmt.Sprintf("pre-check's %s step gives %s %q, want %s", p.step, k, s.Env[k], v))
			}
		}
		for _, h := range p.holds {
			if !strings.Contains(s.Run, h) {
				out = append(out, fmt.Sprintf("pre-check's %s step does not hold %s", p.step, h))
			}
		}
	}
	return out
}

// preCheckStepNamed is job's step named name.
func preCheckStepNamed(job preCheckJob, name string) (preCheckStep, bool) {
	for _, s := range job.Steps {
		if s.Name == name {
			return s, true
		}
	}
	return preCheckStep{}, false
}

// preCheckScopeProblems holds the tokens and the caches: the workflow's token and the check job's read contents
// alone, the heads job's reads contents and pull requests, and the check job runs no action but checkout, which
// keeps no credential, and setup-go with its cache off, so nothing it runs restores or saves a cache in main's
// scope.
func preCheckScopeProblems(w preCheckWorkflow) []string {
	var out []string
	for _, p := range []struct {
		who       string
		got, want map[string]string
	}{
		{"the workflow", w.Permissions, map[string]string{"contents": "read"}},
		{"the heads job", w.Jobs["heads"].Permissions, map[string]string{"contents": "read", "pull-requests": "read"}},
		{"the check job", w.Jobs["check"].Permissions, map[string]string{"contents": "read"}},
	} {
		if !maps.Equal(p.got, p.want) {
			out = append(out, fmt.Sprintf("pre-check: %s's permissions are %v, want %v", p.who, p.got, p.want))
		}
	}
	for _, s := range w.Jobs["check"].Steps {
		switch {
		case s.Uses == "":
		case strings.HasPrefix(s.Uses, "actions/checkout@"):
			if fmt.Sprint(s.With["persist-credentials"]) != "false" {
				out = append(out, "pre-check's checkout keeps its credential on a runner that runs a head")
			}
		case strings.HasPrefix(s.Uses, "actions/setup-go@"):
			if fmt.Sprint(s.With["cache"]) != "false" {
				out = append(out, "pre-check's setup-go restores and saves a cache in main's scope")
			}
		default:
			out = append(out, fmt.Sprintf("pre-check's check job uses %s: it runs only checkout and setup-go, so no action restores or saves a cache in main's scope", s.Uses))
		}
	}
	return out
}

// preCheckProblems is what is wrong with pre-check.yml's text: its pins, its tokens and caches, and any run that
// splices an expression into its script rather than reading it from env.
func preCheckProblems(t *testing.T, text string) []string {
	t.Helper()
	w := preCheckOf(t, text)
	out := preCheckPinProblems(w)
	out = append(out, preCheckScopeProblems(w)...)
	for name, job := range w.Jobs {
		for _, s := range job.Steps {
			if strings.Contains(s.Run, "${{") {
				out = append(out, fmt.Sprintf("pre-check's %s job splices an expression into a script; it reads it from env", name))
			}
		}
	}
	return out
}

// TestThePreCheckRunsOnlyReviewedHeadsAndWritesNoCache holds pre-check.yml, a run dispatched on main and so in
// main's cache scope, to running only code a reviewer read: each head N@sha, the sha full, refused when its
// pull request's head is in a fork or is not that sha at dispatch, refused unless refs/pull/N/head is that sha at
// checkout, the sha merged and not the ref; and the job that runs a head restores and saves no cache, with a
// token that reads contents alone. Planted: a bare number, a fork's head, a head moved since its review at
// dispatch, no pin at checkout, the ref merged, the sha spliced into a script, setup-go's cache on, a cache action,
// the check job's token widened, the check job with no permissions of its own, and the checkout keeping its
// credential. Risk: a head pushed after its MERGE, or a fork's, runs in main's scope and plants a cache entry that
// main and every pull request restore.
func TestThePreCheckRunsOnlyReviewedHeadsAndWritesNoCache(t *testing.T) {
	t.Parallel()
	text := read(t, ".github/workflows/pre-check.yml")
	for _, p := range preCheckProblems(t, text) {
		t.Error(p)
	}
	const (
		checkScope = "    permissions:\n      contents: read\n    strategy:\n"
		cacheStep  = "      - uses: actions/cache@0400d5f644dc74513175e3cd8d07132dd4860809 # v4.2.4\n        with:\n          path: .tools\n          key: tools\n"
	)
	plants := []struct{ name, text string }{
		{"a bare number", strings.Replace(text, `^([1-9][0-9]{0,6})@([0-9a-f]{40})$`, `^([1-9][0-9]{0,6})$`, 1)},
		{"a fork's head", strings.Replace(text, `if [ "$repo" != "$REPO" ]; then`, `if false; then`, 1)},
		{"a head moved since its review", strings.Replace(text, `if [ "$head" != "$sha" ]; then`, `if false; then`, 1)},
		{"no pin at checkout", strings.Replace(text, `if [ "$got" != "$SHA" ]; then`, `if false; then`, 1)},
		{"the ref merged", strings.Replace(text, `merge --no-ff --no-edit "$SHA"`, `merge --no-ff --no-edit "pull/$PR"`, 1)},
		{"the sha spliced into a script", strings.Replace(text, `echo "#$PR at $SHA"`, `echo "#$PR at ${{ matrix.head.sha }}"`, 1)},
		{"setup-go's cache on", strings.Replace(text, "          cache: false\n", "          cache: true\n", 1)},
		{"a cache action", strings.Replace(text, "      - name: selector\n", cacheStep+"      - name: selector\n", 1)},
		{"the check job's token widened", strings.Replace(text, checkScope, "    permissions:\n      contents: read\n      actions: write\n    strategy:\n", 1)},
		{"the check job with no permissions of its own", strings.Replace(text, checkScope, "    strategy:\n", 1)},
		{"the checkout keeping its credential", strings.Replace(text, "persist-credentials: false", "persist-credentials: true", 1)},
	}
	for _, p := range plants {
		if p.text == text {
			t.Errorf("%s: the plant changed nothing; the workflow's text moved under it", p.name)
			continue
		}
		if len(preCheckProblems(t, p.text)) == 0 {
			t.Errorf("%s: planted, and the check found nothing", p.name)
		}
	}
}
