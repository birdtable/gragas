package configtest

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
)

// gitTimeout bounds one git a test runs: long enough for a clone of a
// test's own repository under load, short enough that a git waiting on a
// prompt fails the test, not the run.
const gitTimeout = 2 * time.Minute

// gitOutput caps each stream of one git a test runs.
const gitOutput = 64 << 20

// gitDrain is how long the pipes of one git a test runs are read once its
// tree is killed: a helper git started and left holding one ends by then.
const gitDrain = 10 * time.Second

// Pipes are the streams of one git a test runs beyond what GitPiped answers:
// what git reads, and writers given what it writes as it writes it, for a
// server a test plays that answers a client while git runs. A nil field is
// none.
type Pipes struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// limit is GitWithin's; zero is gitTimeout.
	limit time.Duration
}

// GitRun runs the host's git (Git, testenv.GitPath) in dir with env as its
// whole environment, through go-proc's proc.Run, so the run is a tree of its
// own, killed whole at its end, and no test builds an exec.Cmd for git. Its
// arguments are args after -c gc.auto=0 -c maintenance.auto=false, as no
// detached child of git's own work may hold the output of the run that started
// it; a repository the product's git runs in holds both keys in its own
// configuration, by gittest or by gittest.SetConfig after a raw init or clone.
// It answers what git wrote to each stream and its exit code: an exit other
// than 0 is no error, a run that could not start or was ended is. env is the
// caller's, gittest.Git of a home or gitenv.Env over Inherited.
func GitRun(t testing.TB, dir string, env []string, args ...string) (stdout, stderr []byte, code int, err error) {
	t.Helper()
	return GitPiped(t, dir, env, Pipes{}, args...)
}

// GitPiped is GitRun with git reading p.Stdin and writing to p.Stdout and
// p.Stderr as well as to what it answers.
func GitPiped(t testing.TB, dir string, env []string, p Pipes, args ...string) (stdout, stderr []byte, code int, err error) {
	t.Helper()
	return pipedGit(t.Context(), Git(t), dir, env, p, args...)
}

// GitWithin is GitRun under limit in place of gitTimeout, for the one git of a
// test that is known to take longer: adding a whole tree on a busy runner.
func GitWithin(t testing.TB, dir string, env []string, limit time.Duration, args ...string) (stdout, stderr []byte, code int, err error) {
	t.Helper()
	return pipedGit(t.Context(), Git(t), dir, env, Pipes{limit: limit}, args...)
}

// GitRunner is GitPiped with no t, for a goroutine of a test that may not fail it.
type GitRunner func(dir string, env []string, p Pipes, args ...string) (stdout, stderr []byte, code int, err error)

// PipedGit is GitPiped found now, on the test's goroutine, for a goroutine of
// the test's to run: a server's handler. Finding git may fail t, which only
// the test's goroutine may do, so PipedGit finds it and answers a runner that
// takes no t and fails nothing; the runner's git ends with the test.
func PipedGit(t testing.TB) GitRunner {
	t.Helper()
	ctx, git := t.Context(), Git(t)
	return func(dir string, env []string, p Pipes, args ...string) ([]byte, []byte, int, error) {
		return pipedGit(ctx, git, dir, env, p, args...)
	}
}

// pipedGit runs the git at path with the test's auto gc and maintenance off.
func pipedGit(ctx context.Context, path, dir string, env []string, p Pipes, args ...string) (stdout, stderr []byte, code int, err error) {
	limit := p.limit
	if limit == 0 {
		limit = gitTimeout
	}
	r, err := proc.Run(ctx, proc.Cmd{
		Path: path, Args: append([]string{"-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...),
		Dir: dir, Env: env, Stdin: p.Stdin, Stdout: p.Stdout, Stderr: p.Stderr,
		Timeout: limit, MaxOutput: gitOutput, Drain: gitDrain,
	})
	return r.Stdout, r.Stderr, r.Code, err
}

// MustGit is GitRun that fails t unless git ends 0, naming args and what git
// wrote to stderr, and answers its stdout.
func MustGit(t testing.TB, dir string, env []string, args ...string) []byte {
	t.Helper()
	out, errOut, code, err := GitRun(t, dir, env, args...)
	if err != nil || code != 0 {
		t.Fatalf("git %q in %s: exit %d, %v: %s", args, dir, code, err, errOut)
	}
	return out
}
