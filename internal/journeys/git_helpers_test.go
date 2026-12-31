package journeys

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The helpers of the journeys that run the built binary over a real git
// repository (tests.doubles.5): the promote rulebook, committed once, and a
// change made on top of it.

// stagedRepo is the promote rulebook in a repository of its own with one
// commit, and the environment its rule commands and git run in.
func stagedRepo(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = promoteRepo(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	if who := strings.TrimSpace(gitIn(t, dir, env, "log", "-1", "--format=%an <%ae>")); who != "Test Person <test@example.test>" {
		t.Fatalf("git committed as %q, not ruleEnv's person: the home's .gitconfig was not read", who)
	}
	return dir, env
}

// gitEnv is the environment a journey's git runs in: gittest.Git of the test's
// home, which reads no settings of the machine, with the fixed person of ruleEnv
// as the identity, so a commit of a journey is by the person the binary's own
// git reads from the home's .gitconfig. What is appended wins.
func gitEnv(env map[string]string) []string {
	return append(gittest.Git(env[homeKey]),
		"GIT_AUTHOR_NAME=Test Person", "GIT_AUTHOR_EMAIL=test@example.test",
		"GIT_COMMITTER_NAME=Test Person", "GIT_COMMITTER_EMAIL=test@example.test")
}

// gitIn runs git in dir as the binary runs it, in gitEnv.
func gitIn(t *testing.T, dir string, env map[string]string, args ...string) string {
	t.Helper()
	stdout, stderr, code, err := configtest.GitRun(t, dir, gitEnv(env), append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	if err != nil || code != 0 {
		t.Fatalf("git %v: exit %d, %v\n%s", args, code, err, append(stdout, stderr...))
	}
	return string(append(stdout, stderr...))
}

// commitAll stages every file and commits it.
func commitAll(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	msg := filepath.Join(testenv.TempDir(t), "message")
	filestest.WriteFile(t, msg, []byte("a step of the journey\n"))
	gitIn(t, dir, env, "add", "-A")
	gitIn(t, dir, env, "commit", "-q", "-F", msg)
}

// withdrawApplied withdraws the release with its reason, applied, which
// writes withdrawn.json and one history line; a rulebook has no other command
// that plans a change now, so this line and init's are the only ones the gate reads. The release's tag v<release> is made at
// HEAD first when the repository has none.
func withdrawApplied(t *testing.T, dir string, env map[string]string, release string) {
	t.Helper()
	withdrawBecause(t, dir, env, release, "a rule that refuses good code")
}

// withdrawBecause is withdrawApplied with the reason the withdraw gives.
func withdrawBecause(t *testing.T, dir string, env map[string]string, release, reason string) {
	t.Helper()
	if gitTry(t, dir, env, "rev-parse", "-q", "--verify", "refs/tags/v"+release) != nil {
		gitIn(t, dir, env, "tag", "v"+release)
	}
	if r := run(t, dir, env, "withdraw", release, "--reason", reason, "--apply", "--confirm", release); r.code != 0 {
		t.Fatalf("withdraw %s: exit %d\n%s%s", release, r.code, r.stdout, r.stderr)
	}
}

func edit(t *testing.T, dir, name, old, new string) {
	t.Helper()
	p := filepath.Join(dir, name)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s does not hold %q:\n%s", name, old, b)
	}
	filestest.WriteFile(t, p, []byte(strings.Replace(string(b), old, new, 1)))
}

// gitTry runs git as gitIn does and answers its error, for a merge that
// stops on a conflict the journey then resolves by hand.
func gitTry(t *testing.T, dir string, env map[string]string, args ...string) error {
	t.Helper()
	_, _, code, err := configtest.GitRun(t, dir, gitEnv(env), append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	if err == nil && code != 0 {
		return fmt.Errorf("exit status %d", code)
	}
	return err
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	filestest.WriteFile(t, filepath.Join(dir, name), []byte(body))
}

// whoField is a history line's who, whole.
var whoField = regexp.MustCompile(`"who":"(?:[^"\\]|\\.)*"`)

// allowed fails the test unless r ended done.
func allowed(t *testing.T, what string, r result) {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("%s: exit %d, want done (0)\n%s%s", what, r.code, r.stdout, r.stderr)
	}
}
