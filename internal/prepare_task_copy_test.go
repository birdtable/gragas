package internal

import (
	"strings"
	"testing"
)

// fromTheFolder is the run the script must not make, written in two pieces so no test source opens a pinned tool by its bare name.
const fromTheFolder = "./" + ".tools/bin/task tools"

// preparedTaskRunProblems is what is wrong with how gate/ci-prepare.sh runs the tools task: from a copy of task outside .tools/bin, never
// the file in the folder, which tools-go replaces when it fails the pins and which a system that holds a running exe could not replace.
func preparedTaskRunProblems(script string) []string {
	var out []string
	cp, run := strings.Index(script, `cp ".tools/bin/task$exe" "$task_run/task$exe"`), strings.Index(script, `"$task_run/task$exe" tools`)
	if cp < 0 || run < 0 || cp > run {
		out = append(out, "it does not copy task out of .tools/bin and run the tools task from the copy")
	}
	if strings.Contains(script, fromTheFolder) {
		out = append(out, "it runs the tools task from .tools/bin, where tools-go replaces it under its own run")
	}
	return out
}

// fetchLines are the fetches of the root module and of each module of tools, hatch's go.mod and each tool's own.
func fetchLines() []string {
	return []string{"go mod download", "go -C tools mod download", "go -C tools/task mod download", "go -C tools mod download -modfile=gitleaks.mod", "go -C tools/govulncheck mod download", "go -C tools/go-licenses mod download", "go -C tools/dupl mod download"}
}

// preparedModuleProblems is what is wrong with the modules gate/ci-prepare.sh fetches: the root module's and each of tools', each
// on a line of its own.
func preparedModuleProblems(script string) []string {
	var out []string
	for _, line := range fetchLines() {
		if !strings.Contains(script, "\n"+line+"\n") {
			out = append(out, "it does not run "+line)
		}
	}
	return out
}

// TestThePrepareScriptFetchesTheToolsModulesToo: where the built tools come from the shared folder, nothing builds them, so their modules
// are not in the job's cache: the nightly's macOS legs were red on hatch and dupl with the module proxy off. Plants: each download dropped.
func TestThePrepareScriptFetchesTheToolsModulesToo(t *testing.T) {
	t.Parallel()
	prepare := read(t, "gate/ci-prepare.sh")
	for _, p := range preparedModuleProblems(prepare) {
		t.Errorf("gate/ci-prepare.sh: %s", p)
	}
	for _, line := range fetchLines() {
		planted := strings.Replace(prepare, "\n"+line+"\n", "\n", 1)
		if planted == prepare {
			t.Fatalf("plant %q changes nothing", line)
		}
		if len(preparedModuleProblems(planted)) == 0 {
			t.Errorf("plant without %q is judged sound: the test reads nothing", line)
		}
	}
}

// TestThePrepareScriptRunsTheToolsTaskFromACopy: the release task of tools.lock fails tools.yaml's pins, so tools-go removes it for a
// rebuild, and a system may refuse to delete an exe while it runs: the nightly's Windows prepare was red with "Access is denied". The
// script runs the task from a copy outside the folder. Plants: the run from .tools/bin back, the copy dropped, the copy after the run.
func TestThePrepareScriptRunsTheToolsTaskFromACopy(t *testing.T) {
	t.Parallel()
	prepare := read(t, "gate/ci-prepare.sh")
	for _, p := range preparedTaskRunProblems(prepare) {
		t.Errorf("gate/ci-prepare.sh: %s", p)
	}
	const cp, run = `cp ".tools/bin/task$exe" "$task_run/task$exe"`, `"$task_run/task$exe" tools`
	for _, plant := range []struct{ name, from, to string }{
		{"the run from .tools/bin back", run, fromTheFolder},
		{"the copy dropped", cp, "true"},
		{"the copy after the run", cp + "\n" + run, run + "\n" + cp},
	} {
		planted := strings.Replace(prepare, plant.from, plant.to, 1)
		if planted == prepare {
			t.Fatalf("plant %q changes nothing", plant.name)
		}
		if len(preparedTaskRunProblems(planted)) == 0 {
			t.Errorf("plant %q is judged sound: the test reads nothing", plant.name)
		}
	}
}
