package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// over sets each extra variable once, at extra's value, whatever environ held:
// go-proc hands a child its list as given, and a child reads the first of two
// settings. Risk: the person's GIT_TERMINAL_PROMPT=1 reaching the guard's git
// ahead of the 0 the toolchain sets, so a remote that asks for a password
// waits on a terminal nobody reads.
func TestOverSetsEachExtraVariableOnceAtItsValue(t *testing.T) {
	t.Parallel()
	environ := []string{"KEPT=a", "GIT_TERMINAL_PROMPT=1", "ALSO_KEPT=b", "GIT_OPTIONAL_LOCKS=1", "GIT_TERMINAL_PROMPT=2"}
	got := over(environ, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	want := []string{"KEPT=a", "ALSO_KEPT=b", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"}
	if !slices.Equal(got, want) {
		t.Errorf("over = %q, want %q", got, want)
	}
	if got := over(environ); !slices.Equal(got, environ) {
		t.Errorf("over with nothing extra = %q, want environ as it was", got)
	}
}

// The toolchain's git reads the folder it is given, whatever GIT_ name the
// shell that runs the build set: a GIT_DIR, a GIT_WORK_TREE or a
// GIT_INDEX_FILE of another repository, or a GIT_CONFIG_PARAMETERS, never
// reaches it (go-gitrun's gitenv.Env). Risk: the release built from the
// commit another repository's GIT_DIR names, as a hook or an alias exports
// it. Planted failure: the shell's environment with only the prompt and the
// lock set over it.
func TestTheToolchainsGitReadsTheFolderItIsGiven(t *testing.T) {
	t.Parallel()
	env := gitEnv(t)
	work, other := t.TempDir(), t.TempDir()
	heads := make([]string, 2)
	for i, dir := range []string{work, other} {
		repoGit(t, env, dir, "init", "-q", "-b", "main")
		gittest.SetConfig(t, dir, "gc.auto", "0")
		gittest.SetConfig(t, dir, "maintenance.auto", "false")
		write(t, filepath.Join(dir, "f.txt"), dir+"\n")
		repoGit(t, env, dir, "add", ".")
		repoGit(t, env, dir, "commit", "-q", "-m", "base")
		cmd := configtest.GitCommand(t.Context(), "rev-parse", "HEAD")
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		heads[i] = strings.TrimSpace(string(out))
	}
	gitDir := filepath.Join(other, ".git")
	shell := append(slices.Clone(env),
		"GIT_DIR="+gitDir, "GIT_WORK_TREE="+other, "GIT_INDEX_FILE="+filepath.Join(gitDir, "index"),
		"GIT_CONFIG_PARAMETERS='core.bare'='true'")
	got, code, err := newToolchain(func(string) string { return "" }, shell).Git(t.Context(), work, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || code != 0 {
		t.Fatalf("git rev-parse: code %d, %v", code, err)
	}
	if got = strings.TrimSpace(got); got != heads[0] {
		t.Errorf("the toolchain's git read %s, want the folder's own HEAD %s (the other repository's is %s)", got, heads[0], heads[1])
	}
}

// ended is a run's error in os/exec's words: nil only for an exit of 0.
// Risk: a start test or a goreleaser that exited 1, or was killed, read as
// passing now that go-proc answers an exit as a code and no error.
func TestEndedIsNilOnlyForAnExitOfZero(t *testing.T) {
	t.Parallel()
	ran := errors.New("did not start")
	for _, c := range []struct {
		code int
		err  error
		want string
	}{
		{0, nil, ""},
		{1, nil, "exit status 1"},
		{-1, nil, "ended by a signal"},
		{0, ran, "did not start"},
	} {
		got := ended(proc.Result{Code: c.code}, c.err)
		switch {
		case c.want == "" && got != nil:
			t.Errorf("ended(%d, %v) = %v, want nil", c.code, c.err, got)
		case c.want != "" && (got == nil || got.Error() != c.want):
			t.Errorf("ended(%d, %v) = %v, want %q", c.code, c.err, got, c.want)
		}
	}
}
