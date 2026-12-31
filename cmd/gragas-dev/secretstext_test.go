package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// secrets-text refuses, and says why, before it reads anything when it cannot
// make both readings: no names variable, an empty one, and no pinned hatch or
// gitleaks. The readings themselves are held through the Taskfile
// (internal/secrets_canary_test.go).
func TestATextIsRefusedWhereBothReadingsCannotRun(t *testing.T) {
	t.Parallel()
	file := filepath.Join(testenv.TempDir(t), "squash.txt")
	if err := os.WriteFile(file, []byte("Land the change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const named = namesListVar + "=/a/list"
	for name, c := range map[string]struct {
		env  []string
		args []string
		code int
		want string
	}{
		"the names variable not set": {nil, []string{"--tools", testenv.TempDir(t), file}, exitFailed, namesListVar + " is not set"},
		"the names variable empty":   {[]string{namesListVar + "="}, []string{"--tools", testenv.TempDir(t), file}, exitFailed, namesListVar + " is not set"},
		"no hatch":                   {[]string{named}, []string{"--tools", testenv.TempDir(t), file}, exitFailed, "the pinned hatch cannot run, so nothing was read"},
		"a blank text":               {[]string{named}, []string{"--tools", testenv.TempDir(t), blankText(t)}, exitFailed, "there is no text to scan"},
		"no tools folder":            {[]string{named}, []string{file}, exitUsage, "usage: gragas-dev secrets-text"},
		"no file":                    {[]string{named}, []string{"--tools", testenv.TempDir(t)}, exitUsage, "usage: gragas-dev secrets-text"},
	} {
		var stdout, stderr bytes.Buffer
		code := runSecretsText(t.Context(), c.env, c.args, &stdout, &stderr)
		if code != c.code || !strings.Contains(stderr.String(), c.want) || stdout.Len() != 0 {
			t.Errorf("%s: exit %d, want %d and %q on stderr, and nothing on stdout:\n%s%s", name, code, c.code, c.want, stdout.String(), stderr.String())
		}
	}
}

// blankText is a file of white space alone, which is no text.
func blankText(t *testing.T) string {
	t.Helper()
	path := filepath.Join(testenv.TempDir(t), "blank.txt")
	if err := os.WriteFile(path, []byte(" \n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The readings are given no variable that would change what they read: not a
// push's refs, not a word that allows a change of the rules, not git's own
// folder; HATCH_MOUNTS and the names list's variable stay.
func TestATextsReadingsGetNoVariableOfAPush(t *testing.T) {
	t.Parallel()
	got := textEnv([]string{"LANG=C", "GIT_DIR=/elsewhere", "HATCH_HOOK_REFS=a:b:c", "HATCH_ALLOW_LEAK_RULES=1", "Hatch_Allow_Hooks=1", "HATCH_MOUNTS=/disk", namesListVar + "=/a/list"})
	all := "\n" + strings.Join(got, "\n") + "\n"
	for _, gone := range []string{"GIT_DIR", "HATCH_HOOK_REFS", "HATCH_ALLOW_LEAK_RULES", "Hatch_Allow_Hooks"} {
		if strings.Contains(all, "\n"+gone+"=") {
			t.Errorf("the readings are given %s", gone)
		}
	}
	for _, kept := range []string{"LANG=C", "HATCH_MOUNTS=/disk", namesListVar + "=/a/list", "GIT_CONFIG_NOSYSTEM=1"} {
		if !strings.Contains(all, "\n"+kept+"\n") {
			t.Errorf("the readings are not given %s", kept)
		}
	}
}

// The program the leak check builds in place of a second gitleaks ends as the
// installed one does: its words and its exit code are handed on, and one that
// cannot start is 126. Never 0 but for a gitleaks that ended with 0. The go
// command stands for the installed program here.
func TestTheLeakChecksScannerEndsAsTheInstalledOneDoes(t *testing.T) {
	t.Parallel()
	stand, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		installed, want string
		code            int
		run             *exec.Cmd
	}{
		"it ends with 0":  {stand, "go version", 0, exec.CommandContext(t.Context(), "gitleaks", "version")},
		"it is red":       {stand, "unknown command", 2, exec.CommandContext(t.Context(), "gitleaks", "no-such-word")},
		"it cannot start": {filepath.Join(testenv.TempDir(t), "none"), "the installed gitleaks: ", 126, exec.CommandContext(t.Context(), "gitleaks", "version")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			at := testenv.TempDir(t)
			if _, err := textPin(at, c.installed); err != nil {
				t.Fatal(err)
			}
			build := exec.CommandContext(t.Context(), "go", "build", "-o", "built/", ".")
			build.Dir = at
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("the scanner does not build: %v\n%s", err, out)
			}
			c.run.Path, c.run.Err = exec.LookPath(filepath.Join(at, "built", "gitleaks")) // the build above
			out, err := c.run.CombinedOutput()
			var ended *exec.ExitError
			if err != nil && !errors.As(err, &ended) {
				t.Fatal(err)
			}
			if code := c.run.ProcessState.ExitCode(); code != c.code || !strings.Contains(string(out), c.want) {
				t.Errorf("exit %d, want %d and %q:\n%s", code, c.code, c.want, out)
			}
		})
	}
}
