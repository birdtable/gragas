package configtest

import (
	"context"
	"os/exec"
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
// test starts git, so no helper leaves git's auto gc or maintenance on.
func GitCommand(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "git", GitArgs(args...)...) //nolint:gosec // G204: the program is git, and the arguments are the test's own
}
