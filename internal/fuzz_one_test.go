package internal

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

const (
	fuzzOneFile   = ".github/workflows/fuzz-one.yml"
	fuzzOneScript = "gate/fuzz-one.sh"
)

type fuzzOneWorkflow struct {
	On map[string]struct {
		Inputs map[string]struct {
			Required bool   `json:"required"`
			Type     string `json:"type"`
		} `json:"inputs"`
	} `json:"on"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]struct {
		Permissions map[string]string `json:"permissions"`
		Uses        string            `json:"uses"`
		With        ciTexts           `json:"with"`
		Secrets     any               `json:"secrets"`
		If          string            `json:"if"`
	} `json:"jobs"`
}

// fuzzOneProblems is what is wrong with the text of fuzz-one.yml.
func fuzzOneProblems(t *testing.T, doc string) []string {
	t.Helper()
	var f fuzzOneWorkflow
	ciDocInto(t, doc, &f)
	var out []string
	if keys := slices.Sorted(maps.Keys(f.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "it runs on "+strings.Join(keys, ", ")+", not on a dispatch alone")
	}
	inputs := f.On["workflow_dispatch"].Inputs
	if keys := slices.Sorted(maps.Keys(inputs)); !slices.Equal(keys, []string{"name", "package"}) {
		out = append(out, "its inputs are "+strings.Join(keys, ", ")+", not name and package")
	}
	for name, in := range inputs {
		if !in.Required || in.Type != "string" {
			out = append(out, "input "+name+" is not a required string")
		}
	}
	read := map[string]string{"contents": "read"}
	if !maps.Equal(f.Permissions, read) {
		out = append(out, "the workflow's token does more than read contents")
	}
	if keys := slices.Sorted(maps.Keys(f.Jobs)); !slices.Equal(keys, []string{"fuzz"}) {
		return append(out, "its jobs are "+strings.Join(keys, ", ")+", not fuzz alone")
	}
	job := f.Jobs["fuzz"]
	if !maps.Equal(job.Permissions, read) || job.Secrets != nil || job.If != "" {
		out = append(out, "job fuzz reads more than contents, takes a secret or has an if")
	}
	if job.Uses != "birdtable/ci/.github/workflows/go-flake-hunt.yml@main" {
		out = append(out, "job fuzz is not birdtable/ci's go-flake-hunt, which holds a public run's output back")
	}
	want := ciTexts{"task": "fuzz-one", "prepare": fuzzOneScript, "every-package": "true"}
	if !maps.Equal(job.With, want) {
		out = append(out, "job fuzz gives go-flake-hunt other settings than the task, the check and every-package")
	}
	if strings.Contains(doc, "${{ inputs.") || strings.Contains(doc, "github.event.inputs") {
		out = append(out, "an input is written into the workflow: the script reads it from the event")
	}
	return out
}

// TestTheFuzzOneWorkflowRunsOneTargetAndShowsNoInput: fuzz-one.yml runs by dispatch alone, with a required
// package and name, and is one call of birdtable/ci's go-flake-hunt with the task fuzz-one, which holds
// back everything the task prints in a public repository and uploads nothing. Risk: a run that prints or
// uploads a failing input, writes to the repository, or puts an input into a script. Planted failures:
// each is judged unsound.
func TestTheFuzzOneWorkflowRunsOneTargetAndShowsNoInput(t *testing.T) {
	t.Parallel()
	text := read(t, fuzzOneFile)
	for _, p := range fuzzOneProblems(t, text) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, old, new string }{
		{"a push runs it", "on:\n  workflow_dispatch:\n", "on:\n  push:\n  workflow_dispatch:\n"},
		{"an input is not required", "        required: true\n", "        required: false\n"},
		{"the token writes", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: write\n"},
		{"the job's token writes", "    permissions:\n      contents: read\n", "    permissions:\n      contents: write\n"},
		{"a secret is passed", "    with:\n", "    secrets: inherit\n    with:\n"},
		{"another workflow, which shows the output", "go-flake-hunt.yml@main", "go-lib.yml@main"},
		{"a run that fuzzed nothing is green", "every-package: true", "every-package: false"},
		{"an input in the settings", "      task: fuzz-one\n", "      task: fuzz-one\n      packages: ${{ inputs.package }}\n"},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, fuzzOneFile, plant.old)
			continue
		}
		if len(fuzzOneProblems(t, planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// fuzzOne runs the script in the repository's root with an event that holds the two inputs.
func fuzzOne(t *testing.T, mode, event string, env ...string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(path, []byte(event), 0o600); err != nil {
		t.Fatal(err)
	}
	// Each mode is a literal, so no argument of the command is a variable.
	cmd := exec.CommandContext(t.Context(), "bash", fuzzOneScript)
	if mode == "run" {
		cmd = exec.CommandContext(t.Context(), "bash", fuzzOneScript, "run")
	}
	cmd.Dir = ".."
	cmd.Env = append(append(configtest.Inherited(), "GITHUB_EVENT_PATH="+path, "GITHUB_ACTIONS=", "CI_TEST_JSON=", "CI_TEST_TIMEOUT="), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestFuzzOneRefusesWhatIsNotOneTargetOfThisModule runs gate/fuzz-one.sh's check, and its run, which on a
// person's machine only refuses. Risk: a name that matches nothing is green with no test run, or an input
// becomes a flag, a wildcard or a command.
func TestFuzzOneRefusesWhatIsNotOneTargetOfThisModule(t *testing.T) {
	t.Parallel()
	const pkg, name = "./internal/core/project", "FuzzState"
	event := func(p, n string) string {
		doc, err := json.Marshal(map[string]any{"inputs": map[string]string{"package": p, "name": n}})
		if err != nil {
			t.Fatal(err)
		}
		return string(doc)
	}
	out, err := fuzzOne(t, "check", event(pkg, name))
	if err != nil || !strings.Contains(out, "fuzz-one: "+pkg+" "+name+" for 4m") {
		t.Fatalf("a real target is refused: %v\n%s", err, out)
	}
	for _, tc := range []struct{ why, mode, event, says string }{
		{"no inputs", "check", `{}`, "package is not one ./ path"},
		{"every package", "check", event("./...", name), "package is not one ./ path"},
		{"a folder above", "check", event("./internal/../..", name), "package is not one ./ path"},
		{"two packages", "check", event(pkg+" ./internal/apply", name), "package is not one ./ path"},
		{"a flag", "check", event("-exec=x", name), "package is not one ./ path"},
		{"an import path", "check", event("os", name), "package is not one ./ path"},
		{"no such folder", "check", event("./internal/nowhere", name), "is not a package of this module"},
		{"a test that is no fuzz test", "check", event(pkg, "TestState"), "name is not Fuzz"},
		{"a pattern", "check", event(pkg, "Fuzz.*"), "name is not Fuzz"},
		{"a second line", "check", event(pkg, "FuzzState\nx"), "name is not Fuzz"},
		{"a command", "check", event(pkg, "Fuzz$(x)"), "name is not Fuzz"},
		{"a name the package lacks", "check", event(pkg, "FuzzNothing"), "has no fuzz test FuzzNothing"},
		{"the start of a name", "check", event(pkg, "FuzzStat"), "has no fuzz test FuzzStat"},
		{"another package's target", "check", event("./internal/apply", name), "has no fuzz test FuzzState"},
		{"a run on a person's machine", "run", event(pkg, name), "fuzzing runs on GitHub"},
	} {
		out, err := fuzzOne(t, tc.mode, tc.event)
		if err == nil || !strings.Contains(out, "fuzz-one: refused: ") || !strings.Contains(out, tc.says) {
			t.Errorf("%s: %v\n%s\nwant a refusal that says %q", tc.why, err, out, tc.says)
		}
	}
}

// TestFuzzOneRunsThatTargetAloneForABoundedTime runs gate/fuzz-one.sh run as a hosted runner would, with a
// stand-in for go that answers list and writes down any other call, so nothing is fuzzed. Risk: a run that
// takes other tests, other packages or no bound, or whose events never reach the hunt's count.
func TestFuzzOneRunsThatTargetAloneForABoundedTime(t *testing.T) {
	t.Parallel()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stand, err := os.ReadFile(filepath.Join("testdata", "fuzz-one", "go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go"), stand, 0o700); err != nil {
		t.Fatal(err)
	}
	events := filepath.Join(dir, "events.json")
	out, err := fuzzOne(t, "run", `{"inputs":{"package":"./internal/core/project","name":"FuzzState"}}`,
		"GITHUB_ACTIONS=true", "CI_TEST_JSON="+events, "REAL_GO="+real, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got, err := os.ReadFile(events)
	if err != nil {
		t.Fatal(err)
	}
	const want = "test -json -count=1 -run ^$ -fuzz ^FuzzState$ -fuzztime 4m -timeout 7m ./internal/core/project\n"
	if string(got) != want {
		t.Errorf("go was called with %q, want %q", got, want)
	}
}
