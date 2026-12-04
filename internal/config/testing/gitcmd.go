package configtest

import (
	"context"
	"os/exec"
	"testing"
)

// GitArgs is args after the flags that turn off the work git starts on its own
// after a write, auto gc and auto maintenance: the arguments of every git a test
// runs, for a helper that starts git through a runner of its own. Either can
// leave a detached child holding the output of the run that started it, which
// the test's process tree refuses, so a test's git that commits, merges,
// fetches, tags or adds would fail at random under load. They are -c flags, not
// GIT_CONFIG_COUNT: gragas-dev's task run closes that route on purpose, so only
// the flags hold in every helper.
func GitArgs(args ...string) []string {
	return append([]string{"-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)
}

// GitCommand is the git on the PATH run with GitArgs(args...): the one way a
// test starts git, so no helper leaves git's auto gc or maintenance on. The
// program is the constant git and the arguments are appended after, as the
// stand-in's build starts go.
func GitCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git")
	cmd.Args = append(cmd.Args, GitArgs(args...)...)
	return cmd
}

// QuietRepo writes gc.auto=0 and maintenance.auto=false into the local
// configuration of the repository at dir. GitArgs reaches only the git a test
// starts itself; the git the product starts in a test's repository, a fetch in
// gragas-dev landing say, reads the repository's own configuration, so a test
// that makes a repository, by init, clone or gittest.Repo, quiets it next;
// TestNoTestMakesARepositoryItLeavesLoud holds every test to that. The child
// gets Inherited(), so no GIT_DIR of a hook that runs the tests turns the
// write to another repository.
func QuietRepo(t testing.TB, dir string) {
	t.Helper()
	for _, kv := range [][2]string{{"gc.auto", "0"}, {"maintenance.auto", "false"}} {
		cmd := GitCommand(t.Context(), "-C", dir, "config", "--local", kv[0], kv[1])
		cmd.Env = Inherited()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git config --local %s %s in %s: %v: %s", kv[0], kv[1], dir, err, out)
		}
	}
}
