package internal

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// goldenUpdateFile is the one workflow that passes -update: a change's builder dispatches it, and birdtable/ci's
// go-golden-update writes the goldens of one test and uploads them for the builder to commit with the change, for the
// team's reviewer to read.
const goldenUpdateFile = ".github/workflows/golden-update.yml"

// goldenSetupScript is golden-update.yml's prepare: the host and the tools, before go test -update.
const goldenSetupScript = ".github/scripts/golden-setup.sh"

// goldenSetupHistory is the fetch the script holds: the checkout has depth 1, and the tests that read the
// merge base with origin's main are red without the history and that branch.
const goldenSetupHistory = `git fetch --unshallow --no-tags "$GITHUB_SERVER_URL/$GITHUB_REPOSITORY" +refs/heads/main:refs/remotes/origin/main`

// goldenUpdatePushes is a command that pushes or reaches the remote, as a word of a script: at a line's start or after
// a space, a shell operator, a backtick or a path's /, so a message such as "through a link" is not gh.
var goldenUpdatePushes = regexp.MustCompile(`(?m)(?:^|[\s;&|(/` + "`" + `])(git\s+(?:push|remote|config)|gh)(?:[\s;&|)` + "`" + `]|$)`)

// goldenSetupUpdate is -update passed as a word, not a name that holds it (golden-update.yml).
var goldenSetupUpdate = regexp.MustCompile(`(?:^|[\s"'])-update(?:[\s"';)]|=|$)`)

// goldenUpdateCall is a call of birdtable/ci's go-golden-update at main.
var goldenUpdateCall = regexp.MustCompile(`^birdtable/ci/\.github/workflows/go-golden-update\.yml@main$`)

type goldenUpdateWorkflow struct {
	On map[string]struct {
		Inputs map[string]struct {
			Required bool   `json:"required"`
			Type     string `json:"type"`
		} `json:"inputs"`
	} `json:"on"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]struct {
		Permissions map[string]string `json:"permissions"`
		If          string            `json:"if"`
		Uses        string            `json:"uses"`
		With        ciTexts           `json:"with"`
		Steps       []json.RawMessage `json:"steps"`
	} `json:"jobs"`
}

// TestTheGoldenUpdateWorkflowPushesNothing: golden-update.yml runs by dispatch alone, with a required
// branch, package and pattern, and is one call of birdtable/ci's go-golden-update at main,
// which refuses an input that is not a plain branch, a ./ package and a one-line pattern, resolves the
// branch's one head on this repository, checks out that commit with no credential kept, passes -update
// and uploads what changed. Its token reads the repository's contents alone and no secret is read, so
// nothing is written back. Its prepare, golden-setup.sh, runs no push, no gh and no -update. No other
// workflow passes -update, since no gate does. Risk: a workflow that rewrites goldens and commits them,
// so a gate passes the goldens it just wrote, or a call whose code moves under it. Planted failures:
// each is judged unsound.
func TestTheGoldenUpdateWorkflowPushesNothing(t *testing.T) {
	text, setup := read(t, goldenUpdateFile), read(t, goldenSetupScript)
	for _, p := range goldenUpdateProblems(text) {
		t.Error(p)
	}
	for _, p := range goldenSetupProblems(setup) {
		t.Error(p)
	}
	const stepsJob = "\n  push:\n    runs-on: ubuntu-latest\n    steps:\n      - run: git push origin HEAD\n"
	for _, plant := range []struct{ name, old, new string }{
		{"a push runs it", "on:\n  workflow_dispatch:\n", "on:\n  push:\n  workflow_dispatch:\n"},
		{"an input is not required", "        required: true\n", "        required: false\n"},
		{"the workflow's token writes contents", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: write\n"},
		{"the token gains another permission", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: read\n  pull-requests: write\n"},
		{"the job's token writes contents", "    permissions:\n      contents: read\n", "    permissions:\n      contents: write\n"},
		{"go-golden-update unpinned", "go-golden-update.yml@", "go-golden-update.yml@v1 #"},
		{"a job of steps beside the call", "\n  update:\n", stepsJob + "\n  update:\n"},
		{"the call behind an if", "  update:\n    uses:", "  update:\n    if: github.ref_name == 'main'\n    uses:"},
		{"the branch is not the input", "branch: ${{ inputs.branch }}", "branch: main"},
		{"no prepare", "      prepare: " + goldenSetupScript + "\n", ""},
		{"an input of its own", "      prepare: " + goldenSetupScript + "\n", "      prepare: " + goldenSetupScript + "\n      timeout-minutes: 360\n"},
		{"a secret read", "pattern: ${{ inputs.pattern }}", "pattern: ${{ secrets.PATTERN }}"},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, goldenUpdateFile, plant.old)
			continue
		}
		if len(goldenUpdateProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
	const last = "go mod download\n"
	for _, plant := range []struct{ name, old, new string }{
		{"it pushes", last, last + "git push origin HEAD\n"},
		{"it runs gh", last, last + "gh pr list\n"},
		{"it runs gh in backticks", last, last + "n=`gh pr list`\n"},
		{"it runs gh by its path", last, last + ".tools/bin/gh pr list\n"},
		{"it runs -update itself", last, last + "go test ./... -update\n"},
		{"it reads a secret", last, last + "echo \"${{ secrets.GITHUB_TOKEN }}\"\n"},
		{"an error goes on", "set -euo pipefail\n", "set -u\n"},
		{"no history", goldenSetupHistory + "\n", ""},
		{"the history stays shallow", "--unshallow ", ""},
		{"origin's main is not brought", " +refs/heads/main:refs/remotes/origin/main", ""},
	} {
		planted := strings.Replace(setup, plant.old, plant.new, 1)
		if planted == setup {
			t.Errorf("plant %q: %s holds no %q", plant.name, goldenSetupScript, plant.old)
			continue
		}
		if len(goldenSetupProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
	// A word that only holds gh or git push is no command: each of these is judged sound.
	for _, sound := range []string{"echo \"$f is reached through a link\"\n", "echo \"a sigh, then a git pushover\"\n"} {
		if p := goldenSetupProblems(setup + sound); len(p) != 0 {
			t.Errorf("the message %q is judged a command: %v", sound, p)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := ".github/workflows/" + e.Name()
		if name != goldenUpdateFile && strings.Contains(read(t, name), "-update") {
			t.Errorf("%s names -update: only %s, which no gate runs, may", name, goldenUpdateFile)
		}
	}
}

// goldenUpdateProblems is what is wrong with the text of golden-update.yml.
func goldenUpdateProblems(text string) []string {
	doc, err := ordered.ParseTextKeys([]byte(text))
	if err != nil {
		return []string{err.Error()}
	}
	var w goldenUpdateWorkflow
	if err := json.Unmarshal([]byte(ordered.JSON(doc, 0)), &w); err != nil {
		return []string{err.Error()}
	}
	var out []string
	readOnly := func(where string, p map[string]string) {
		if len(p) != 1 || p["contents"] != "read" {
			out = append(out, where+"'s permissions are "+fmt.Sprint(p)+", not contents: read alone")
		}
	}
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "it runs on "+strings.Join(keys, ", ")+", not by dispatch alone")
	}
	in := w.On["workflow_dispatch"].Inputs
	if keys := slices.Sorted(maps.Keys(in)); !slices.Equal(keys, []string{"branch", "package", "pattern"}) {
		out = append(out, "its inputs are "+strings.Join(keys, ", ")+", not branch, package and pattern")
	}
	for name, i := range in {
		if !i.Required || i.Type != "string" {
			out = append(out, "its input "+name+" is not a required string")
		}
	}
	readOnly("the workflow", w.Permissions)
	if strings.Contains(text, "secrets.") {
		out = append(out, "it reads a secret")
	}
	if keys := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(keys, []string{"update"}) {
		out = append(out, "its jobs are "+strings.Join(keys, ", ")+", not update alone: every step is go-golden-update's")
	}
	job, ok := w.Jobs["update"]
	if !ok {
		return out
	}
	readOnly("job update", job.Permissions)
	if !goldenUpdateCall.MatchString(job.Uses) || len(job.Steps) > 0 || job.If != "" {
		out = append(out, "job update is not one call of birdtable/ci's go-golden-update at main, with no if")
	}
	want := ciTexts{
		"branch":  "${{ inputs.branch }}",
		"package": "${{ inputs.package }}",
		"pattern": "${{ inputs.pattern }}",
		"prepare": goldenSetupScript,
	}
	if !maps.Equal(job.With, want) {
		out = append(out, "job update gives go-golden-update "+fmt.Sprint(job.With)+", not "+fmt.Sprint(want))
	}
	return out
}

// goldenSetupProblems is what is wrong with golden-setup.sh: it stops at its first error, fetches the
// history and origin's main, and it pushes nothing, runs no gh, reads no secret and passes no -update.
func goldenSetupProblems(script string) []string {
	var out []string
	if !strings.Contains(script, "\nset -euo pipefail\n") {
		out = append(out, "golden-setup.sh does not stop at its first error: set -euo pipefail")
	}
	if !strings.Contains(script, "\n"+goldenSetupHistory+"\n") {
		out = append(out, "golden-setup.sh does not fetch the history and origin's main: "+goldenSetupHistory)
	}
	for _, m := range goldenUpdatePushes.FindAllStringSubmatch(script, -1) {
		out = append(out, "golden-setup.sh runs "+m[1])
	}
	if strings.Contains(script, "secrets.") || strings.Contains(script, "${{") {
		out = append(out, "golden-setup.sh reads an expression or a secret")
	}
	if goldenSetupUpdate.MatchString(script) {
		out = append(out, "golden-setup.sh passes -update: go-golden-update's test step alone does")
	}
	return out
}

// testWorkflowFile is the workflow that runs the tests: on a drain's pull request, the merge queue,
// and a pull request labelled ci:full, a red/** branch's among them, whose planted breaks prove a
// pull request's guards.
const testWorkflowFile = ".github/workflows/test.yml"

type redRunWorkflow struct {
	On struct {
		Push struct {
			Branches []string `json:"branches"`
		} `json:"push"`
	} `json:"on"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]struct {
		If          string            `json:"if"`
		Uses        string            `json:"uses"`
		With        map[string]any    `json:"with"`
		Permissions map[string]string `json:"permissions"`
		Steps       []struct {
			Name string         `json:"name"`
			Uses string         `json:"uses"`
			With map[string]any `json:"with"`
		} `json:"steps"`
	} `json:"jobs"`
}

// TestARedBranchRunsTheTestsAndKeepsNothing: a red/** branch's pull request labelled ci:full runs
// test.yml's call, so its run is the red line of the guards it breaks; a push runs on main alone,
// and runs no job there. The run can keep
// nothing past itself: the workflow's token reads contents and no job's token writes, the file names
// no secret, and no step saves a cache (no actions/cache, and the call's cache is off or read, which never write). With no write and no secret, a red run records nothing and pushes nothing,
// and red/** is not main. Risk: a red
// branch whose labelled run never starts, so a guard is called proved on no run, or a run of planted breaks
// that writes the repository, reads a secret or leaves a cache that a run on main restores.
// Planted failures: each is judged unsound.
func TestARedBranchRunsTheTestsAndKeepsNothing(t *testing.T) {
	text := read(t, testWorkflowFile)
	for _, p := range redRunProblems(text) {
		t.Error(p)
	}
	const never = "      macos: never\n"
	const verdictStep = "    steps:\n      - uses: birdtable/ci/actions/verdict@"
	for _, plant := range []struct{ name, old, new string }{
		{"a push to red/** runs it", "branches: [main]", "branches: [main, 'red/**']"},
		{"a push to any branch runs it", "branches: [main]", "branches: [main, '**']"},
		{"ci:full runs no call", "    if: ${{ !github.event.repository.private && (github.event_name == 'merge_group' || github.event_name == 'pull_request' && !(github.event.action == 'labeled' && !contains(fromJSON('[\"ci:full\",\"ci:os\",\"ci:race-all\"]'), github.event.label.name)) && (contains(github.event.pull_request.labels.*.name, 'ci:full') || ", "    if: ${{ !github.event.repository.private && (github.event_name == 'merge_group' || github.event_name == 'pull_request' && !(github.event.action == 'labeled' && !contains(fromJSON('[\"ci:full\",\"ci:os\",\"ci:race-all\"]'), github.event.label.name)) && ("},
		{"the workflow's token writes contents", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: write\n"},
		{"a job's token writes", "    permissions:\n      contents: read\n", "    permissions:\n      contents: write\n"},
		{"the shared call reads a secret", never, never + "      token: ${{ secrets.RELEASE_TOKEN }}\n"},
		{"the shared call saves its cache", "      cache: read\n", "      cache: on\n"},
		{"the shared call names no cache", "      cache: read\n", ""},
		{"a step saves a cache", verdictStep, "    steps:\n      - uses: actions/cache/save@v4\n        with:\n          path: .tools\n          key: tools\n      - uses: birdtable/ci/actions/verdict@"},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, testWorkflowFile, plant.old)
			continue
		}
		if len(redRunProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// redRunProblems is what is wrong with the text of test.yml for a run of a red/** branch's pull
// request labelled ci:full.
func redRunProblems(text string) []string {
	doc, err := ordered.ParseTextKeys([]byte(text))
	if err != nil {
		return []string{err.Error()}
	}
	var w redRunWorkflow
	if err := json.Unmarshal([]byte(ordered.JSON(doc, 0)), &w); err != nil {
		return []string{err.Error()}
	}
	var out []string
	if b := slices.Sorted(slices.Values(w.On.Push.Branches)); !slices.Equal(b, []string{"main"}) {
		out = append(out, "a push runs it on "+fmt.Sprint(b)+", not on main alone")
	}
	if ci := w.Jobs["ci"].If; !strings.Contains(ci, "contains(github.event.pull_request.labels.*.name, 'ci:full')") {
		out = append(out, "the ci job's if, "+fmt.Sprintf("%q", ci)+", does not run the call on a pull request labelled ci:full, so a red branch's run proves nothing")
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, "the workflow's permissions are "+fmt.Sprint(w.Permissions)+", not contents: read alone")
	}
	if strings.Contains(text, "secrets.") {
		out = append(out, "it names a secret")
	}
	for name, job := range w.Jobs {
		// off restores and saves nothing; read restores and saves nothing either, because go-lib's save writes only on main's schedule or
		// dispatch and test.yml has neither trigger (the push is held to main above, and a pull request or merge group never writes).
		if cache := fmt.Sprint(job.With["cache"]); job.Uses != "" && cache != "off" && cache != "false" && cache != "read" {
			out = append(out, "job "+name+"'s call of "+job.Uses+" does not set cache: off or read, so a red run may save a cache")
		}
		for scope, level := range job.Permissions {
			if level != "read" && level != "none" {
				out = append(out, "job "+name+"'s token may "+level+" "+scope)
			}
		}
		for _, s := range job.Steps {
			if strings.HasPrefix(s.Uses, "actions/cache") {
				out = append(out, "job "+name+" uses "+s.Uses+": a red run saves a cache")
			}
			if strings.HasPrefix(s.Uses, "actions/setup-") && s.With["cache"] != false {
				out = append(out, "job "+name+"'s "+s.Uses+" saves its cache: cache is not false")
			}
		}
	}
	return out
}
