package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secrets-text refuses, and says why, before it reads anything when it cannot
// make both readings: no names variable, an empty one, and no pinned hatch or
// gitleaks. The readings themselves are held through the Taskfile
// (internal/secrets_canary_test.go).
func TestATextIsRefusedWhereBothReadingsCannotRun(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "squash.txt")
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
		"the names variable not set": {nil, []string{"--tools", t.TempDir(), file}, exitFailed, namesListVar + " is not set"},
		"the names variable empty":   {[]string{namesListVar + "="}, []string{"--tools", t.TempDir(), file}, exitFailed, namesListVar + " is not set"},
		"no hatch":                   {[]string{named}, []string{"--tools", t.TempDir(), file}, exitFailed, "the pinned hatch cannot run, so nothing was read"},
		"a blank text":               {[]string{named}, []string{"--tools", t.TempDir(), blankText(t)}, exitFailed, "there is no text to scan"},
		"no tools folder":            {[]string{named}, []string{file}, exitUsage, "usage: gragas-dev secrets-text"},
		"no file":                    {[]string{named}, []string{"--tools", t.TempDir()}, exitUsage, "usage: gragas-dev secrets-text"},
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
	path := filepath.Join(t.TempDir(), "blank.txt")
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
	got := textEnv([]string{"PATH=/bin", "GIT_DIR=/elsewhere", "HATCH_HOOK_REFS=a:b:c", "HATCH_ALLOW_LEAK_RULES=1", "Hatch_Allow_Hooks=1", "HATCH_MOUNTS=/disk", namesListVar + "=/a/list"})
	all := "\n" + strings.Join(got, "\n") + "\n"
	for _, gone := range []string{"GIT_DIR", "HATCH_HOOK_REFS", "HATCH_ALLOW_LEAK_RULES", "Hatch_Allow_Hooks"} {
		if strings.Contains(all, "\n"+gone+"=") {
			t.Errorf("the readings are given %s", gone)
		}
	}
	for _, kept := range []string{"PATH=/bin", "HATCH_MOUNTS=/disk", namesListVar + "=/a/list", "GIT_CONFIG_NOSYSTEM=1"} {
		if !strings.Contains(all, "\n"+kept+"\n") {
			t.Errorf("the readings are not given %s", kept)
		}
	}
}
