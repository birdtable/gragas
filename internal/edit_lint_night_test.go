package internal

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// editLintNight runs gate/ci-edit-lint.sh in a tree of its own, its programs the stand-ins of testdata/edit-lint-night, so
// nothing real starts, with env over the caller's and none of the words of a hosted runner or a token but those given. It
// answers what the script said, what the stand-ins were asked for, in order, and how it ended.
func editLintNight(t *testing.T, env ...string) (out, asked string, err error) {
	t.Helper()
	dir := testenv.TempDir(t)
	for path, text := range map[string]string{
		"gate/ci-edit-lint.sh": read(t, "gate/ci-edit-lint.sh"),
		"bin/task":             read(t, "internal/testdata/edit-lint-night/task"),
		"bin/date":             read(t, "internal/testdata/edit-lint-night/date"),
		".tools/bin/node":      read(t, "internal/testdata/edit-lint-night/node"),
		"explorer/node_modules/.pnpm/eslint@0/node_modules/eslint/package.json": "{}",
	} {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(dir, "log")
	// The shell itself puts the stand-ins first: one that starts with folders of its own ahead of the caller's PATH would
	// otherwise find the system's date.
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `PATH="$PWD/bin:$PATH" exec sh gate/ci-edit-lint.sh bin/task`)
	cmd.Dir = dir
	cmd.Env = append(append(configtest.Inherited(), "LOG="+log, "GITHUB_ACTIONS=", "RUNNER_ENVIRONMENT=", "GH_TOKEN=",
		"GITHUB_TOKEN=", "FAIL_AT=", "NO_SERVER=", "RESTART_AT="), env...)
	said, err := cmd.CombinedOutput()
	got, readErr := os.ReadFile(log)
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatal(readErr)
	}
	return string(said), string(got), err
}

const (
	editLintLine = "lint explorer-edit-lint FILE=packages/core/data/load.ts\n"
	editLintStop = "stop node_modules/eslint_d/bin/eslint_d.js stop\n"
)

// hostedRunner is the two words a hosted runner of GitHub Actions gives, and five warm times under the limit.
func hostedRunner(more ...string) []string {
	return append([]string{"GITHUB_ACTIONS=true", "RUNNER_ENVIRONMENT=github-hosted", "WARM=900 900 900 900 900"}, more...)
}

// TestTheEditLintNightRefusesAMachineOrATokenItMustNotHave holds that no server starts on a machine that is not a hosted
// runner, nor where the server would take a token with it.
func TestTheEditLintNightRefusesAMachineOrATokenItMustNotHave(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		env  []string
		says string
	}{
		"no words":       {nil, "GitHub-hosted runner"},
		"actions alone":  {[]string{"GITHUB_ACTIONS=true"}, "GitHub-hosted runner"},
		"hosted alone":   {[]string{"RUNNER_ENVIRONMENT=github-hosted"}, "GitHub-hosted runner"},
		"a self-hosted":  {[]string{"GITHUB_ACTIONS=true", "RUNNER_ENVIRONMENT=self-hosted"}, "GitHub-hosted runner"},
		"a GH_TOKEN":     {hostedRunner("GH_TOKEN=x"), "no GH_TOKEN"},
		"a GITHUB_TOKEN": {hostedRunner("GITHUB_TOKEN=x"), "no GH_TOKEN"},
	} {
		out, asked, err := editLintNight(t, c.env...)
		if err == nil || !strings.Contains(out, c.says) || asked != "" {
			t.Errorf("%s: %v\n%s\nasked for:\n%s\nwant a refusal that says %q and starts nothing", name, err, out, asked, c.says)
		}
	}
}

// TestTheEditLintNightIsRedWhenTheBestWarmLintIsTwoSeconds holds the judgement: the best of five warm lints, after the one
// that starts the server, is under two seconds or the step is red; the server is stopped either way.
func TestTheEditLintNightIsRedWhenTheBestWarmLintIsTwoSeconds(t *testing.T) {
	t.Parallel()
	all := strings.Repeat(editLintLine, 6) + editLintStop
	out, asked, err := editLintNight(t, hostedRunner("WARM=2600 2100 1999 2500 2200")...)
	if err != nil || asked != all || !strings.Contains(out, "best warm lint of packages/core/data/load.ts took 1999 ms, under 2000 ms") {
		t.Errorf("one warm lint under the limit: %v\n%s\nasked for:\n%s", err, out, asked)
	}
	out, asked, err = editLintNight(t, hostedRunner("WARM=2600 2100 2000 2500 2200")...)
	if err == nil || asked != all || !strings.Contains(out, "took 2000 ms, and the edit tier answers in under 2000 ms") {
		t.Errorf("no warm lint under the limit: %v\n%s\nasked for:\n%s", err, out, asked)
	}
}

// TestTheEditLintNightStopsItsServerWhenALintFails holds that a red lint, the one that starts the server or a timed one,
// ends the step red with the server stopped.
func TestTheEditLintNightStopsItsServerWhenALintFails(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		at    string
		lints int
	}{"the first": {"1", 1}, "a timed one": {"3", 3}} {
		out, asked, err := editLintNight(t, hostedRunner("FAIL_AT="+c.at)...)
		if err == nil || asked != strings.Repeat(editLintLine, c.lints)+editLintStop {
			t.Errorf("%s lint fails: %v\n%s\nasked for:\n%s", name, err, out, asked)
		}
	}
}

// TestTheEditLintNightIsRedWhenNoServerOfTheCheckoutStays holds that the times are a warm server's of this checkout: the
// step is red with no .eslint_d under explorer/node_modules, and when the file changes while the lints are timed.
func TestTheEditLintNightIsRedWhenNoServerOfTheCheckoutStays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ env, says string }{
		"no server":       {"NO_SERVER=1", "no .eslint_d is in explorer/node_modules"},
		"a second server": {"RESTART_AT=4", "the server did not stay"},
	} {
		out, asked, err := editLintNight(t, hostedRunner(c.env)...)
		if err == nil || !strings.Contains(out, c.says) || !strings.HasSuffix(asked, editLintStop) {
			t.Errorf("%s: %v\n%s\nasked for:\n%s\nwant red that says %q, and the server stopped", name, err, out, asked, c.says)
		}
	}
}

// TestTheNightRunsTheEditLintTime holds the way from the night to the script: one extra check on Linux alone, its task,
// and the file the script lints.
func TestTheNightRunsTheEditLintTime(t *testing.T) {
	t.Parallel()
	rows := 0
	for _, e := range nightlyEntries(t, read(t, longRunsFile)) {
		if e.Task == "ci-edit-lint" && len(e.Systems) == 0 && string(e.Timeout) == "8" {
			rows++
		}
	}
	if rows != 1 {
		t.Errorf("the nightly has %d extra checks ci-edit-lint on Linux alone, of 8 minutes, want 1", rows)
	}
	if !strings.Contains(targetSection(read(t, "Taskfile.yml"), "ci-edit-lint"), "      - cmd: sh gate/ci-edit-lint.sh {{.TASK_EXE}}\n") {
		t.Error("ci-edit-lint does not run gate/ci-edit-lint.sh with the task it was started by")
	}
	if !strings.Contains(read(t, "gate/ci-edit-lint.sh"), "\nfile=packages/core/data/load.ts\n") {
		t.Error("the script times another file than the tests stand in for")
	}
	read(t, "explorer/packages/core/data/load.ts")
}

// TestTheEditLintTaskRefusesAFileThatReadsAsAnOption holds that a FILE beginning with - ends explorer-edit-lint before the
// lint: eslint_d looks for some options anywhere in its arguments, after a -- too, so the task refuses the name. The task
// run here is the Taskfile's own, with a stand-in for the program that would start the server.
func TestTheEditLintTaskRefusesAFileThatReadsAsAnOption(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	taskfile := "version: '3'\nvars:\n  GATE: sh stand-in.sh\n  TOOLS: tools\ntasks:\n  explorer-edit-lint:\n" +
		targetSection(read(t, "Taskfile.yml"), "explorer-edit-lint")
	for path, text := range map[string]string{"Taskfile.yml": taskfile, "stand-in.sh": "echo \"$@\" >>asked\n"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	asked := func() string {
		got, err := os.ReadFile(filepath.Join(dir, "asked"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(got)
	}
	for _, file := range []string{"--debug", "--stdin", "--fix-to-stdout", "-x y.ts", "-'.ts"} {
		out, ok := taskIn(t, dir, "explorer-edit-lint", "FILE="+file)
		if ok || !strings.Contains(out, "FILE begins with -") || asked() != "" {
			t.Errorf("FILE=%s: ok %v\n%s\nasked for:\n%s\nwant a refusal and no lint", file, ok, out, asked())
		}
	}
	for _, file := range []string{"packages/core/data/load.ts", "./-x.ts"} {
		out, ok := taskIn(t, dir, "explorer-edit-lint", "FILE="+file)
		if !ok || !strings.HasSuffix(asked(), " "+file+"\n") {
			t.Errorf("FILE=%s: ok %v\n%s\nasked for:\n%s\nwant it linted", file, ok, out, asked())
		}
	}
}
