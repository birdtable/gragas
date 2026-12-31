package internal

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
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
	path := filepath.Join(testenv.TempDir(t), "event.json")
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

// plantedFuzz runs gate/fuzz-one.sh run as a hosted runner would, with a stand-in for go that answers list,
// writes down any other call, prints the planted progress lines as go test -json wraps them and ends with
// exit, so nothing is fuzzed. earlier is what CI_TEST_JSON held before. It returns what the script printed,
// what the run added to CI_TEST_JSON and how the script ended.
func plantedFuzz(t *testing.T, earlier, lines []string, exit int) (string, string, error) {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	stand, err := os.ReadFile(filepath.Join("testdata", "fuzz-one", "go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go"), stand, 0o700); err != nil {
		t.Fatal(err)
	}
	wrapped := func(lines []string) []byte {
		var out []byte
		for _, line := range lines {
			doc, err := json.Marshal(map[string]string{"Action": "output", "Output": line + "\n"})
			if err != nil {
				t.Fatal(err)
			}
			out = append(append(out, doc...), '\n')
		}
		return out
	}
	events, planted := filepath.Join(dir, "events.json"), filepath.Join(dir, "planted.json")
	before := wrapped(earlier)
	for path, data := range map[string][]byte{events: before, planted: wrapped(lines)} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, runErr := fuzzOne(t, "run", `{"inputs":{"package":"./internal/core/project","name":"FuzzState"}}`,
		"GITHUB_ACTIONS=true", "CI_TEST_JSON="+events, "REAL_GO="+real, "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"PLANTED_EVENTS="+planted, "PLANTED_EXIT="+strconv.Itoa(exit))
	got, err := os.ReadFile(events)
	if err != nil {
		t.Fatal(err)
	}
	return out, string(got[len(before):]), runErr
}

// The progress lines of go's fuzzer, in the shape a hosted run printed them (run 47540441662): the baseline,
// then the count of execs every few seconds.
func fuzzBaseline() []string {
	return []string{
		"fuzz: elapsed: 0s, gathering baseline coverage: 0/11 completed",
		"fuzz: elapsed: 0s, gathering baseline coverage: 11/11 completed, now fuzzing with 4 workers",
	}
}

func fuzzGrows() []string {
	return []string{
		"fuzz: elapsed: 3s, execs: 9502 (3167/sec), new interesting: 38 (total: 49)",
		"fuzz: elapsed: 3m30s, execs: 1112659 (5581/sec), new interesting: 300 (total: 311)",
		"fuzz: elapsed: 3m33s, execs: 1112659 (0/sec), new interesting: 300 (total: 311)",
		"fuzz: elapsed: 4m0s, execs: 1129346 (1435/sec), new interesting: 311 (total: 322)",
		"fuzz: elapsed: 4m1s, execs: 1129346 (0/sec), new interesting: 311 (total: 322)",
	}
}

func fuzzStandsStill() []string {
	return []string{
		"fuzz: elapsed: 3s, execs: 9502 (3167/sec), new interesting: 38 (total: 49)",
		"fuzz: elapsed: 1m51s, execs: 1137045 (1563/sec), new interesting: 303 (total: 314)",
		"fuzz: elapsed: 3m30s, execs: 1137045 (0/sec), new interesting: 303 (total: 314)",
		"fuzz: elapsed: 4m1s, execs: 1137045 (0/sec), new interesting: 303 (total: 314)",
	}
}

// TestFuzzOneRunsThatTargetAloneForABoundedTime: the one call of go test names the target alone, with its
// bound, and its events go to the hunt's count. Risk: a run that takes other tests, other packages or no
// bound, or whose events never reach the hunt's count.
func TestFuzzOneRunsThatTargetAloneForABoundedTime(t *testing.T) {
	t.Parallel()
	out, got, err := plantedFuzz(t, nil, fuzzGrows(), 0)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	const want = "test -json -count=1 -run ^$ -fuzz ^FuzzState$ -fuzztime 4m -timeout 7m ./internal/core/project"
	if call, _, _ := strings.Cut(got, "\n"); call != want {
		t.Errorf("go was called with %q, want %q", call, want)
	}
}

// TestFuzzOneIsRedForARunThatStoppedTryingInputs: a run that go ends in PASS is green only when its count of
// execs grew over the last 30 s of the fuzz time, and a failing run keeps its own exit code. Risk: a fuzz
// run that tried no input for minutes is read as a tested target.
func TestFuzzOneIsRedForARunThatStoppedTryingInputs(t *testing.T) {
	t.Parallel()
	const stopped, silent = "not checked: the fuzz run stopped trying inputs at ", "not checked: the fuzz run printed no progress line"
	with := func(lines ...[]string) []string { return slices.Concat(lines...) }
	for name, tc := range map[string]struct {
		earlier, lines []string
		exit, want     int
		says           string
	}{
		"a count that grows is green":               {lines: with(fuzzBaseline(), fuzzGrows())},
		"a count that stands still is red":          {lines: with(fuzzBaseline(), fuzzStandsStill()), want: 1, says: stopped + "1m51s"},
		"lines that end early are red":              {lines: fuzzStandsStill()[:2], want: 1, says: stopped + "1m51s"},
		"no progress line is red":                   {lines: fuzzBaseline(), want: 1, says: silent},
		"an earlier run's lines are not this one's": {earlier: fuzzGrows(), want: 1, says: silent},
		"a failing run keeps its exit code":         {lines: fuzzStandsStill(), exit: 3, want: 3},
	} {
		out, _, err := plantedFuzz(t, tc.earlier, tc.lines, tc.exit)
		code := 0
		if failed := (*exec.ExitError)(nil); errors.As(err, &failed) {
			code = failed.ExitCode()
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if code != tc.want || !strings.Contains(out, tc.says) || tc.says == "" && strings.Contains(out, "not checked") {
			t.Errorf("%s: exit %d, want %d and %q\n%s", name, code, tc.want, tc.says, out)
		}
	}
}
