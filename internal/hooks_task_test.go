package internal

import (
	"github.com/birdtable/go-files/filestest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// hooksGit runs git in dir, with no config of the host's, and returns what it
// printed.
func hooksGit(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := configtest.GitCommand(t.Context())
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = dir
	cmd.Env = append(configtest.Inherited(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Alex", "GIT_AUTHOR_EMAIL=alex@example.com",
		"GIT_COMMITTER_NAME=Alex", "GIT_COMMITTER_EMAIL=alex@example.com")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// mustGit is hooksGit that ends the test on a failure.
func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := hooksGit(t, dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

// hooksClone is a repository of the test's own that holds the two hooks of
// this repository, its tools/go.mod and tools/go.sum, and the real text of its
// hooks and armed tasks, in a Taskfile of nothing else, committed with the
// hooks as programs and named as origin/main. The pinned hatch is copied into
// its .tools/bin, uncommitted, where the tasks run it.
func hooksClone(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustGit(t, dir, "init", "-q", "-b", "main")
	configtest.QuietRepo(t, dir)
	for _, name := range []string{"hooks/pre-commit", "hooks/pre-push", "tools/go.mod", "tools/go.sum"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		filestest.WriteProgram(t, p, []byte(read(t, name)))
	}
	taskfile := "version: '3'\n\ntasks:\n" + taskSection(t, "hooks") + "\n" + taskSection(t, "armed")
	if err := os.WriteFile(filepath.Join(dir, "Taskfile.yml"), []byte(taskfile), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", "-A")
	mustGit(t, dir, "update-index", "--chmod=+x", "hooks/pre-commit", "hooks/pre-push")
	mustGit(t, dir, "commit", "-q", "-m", "base")
	mustGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	placeHatch(t, dir)
	return dir
}

// placeHatch copies the pinned hatch into dir's .tools/bin.
func placeHatch(t *testing.T, dir string) {
	t.Helper()
	from := pinnedPath(t, "hatch")
	body, err := os.ReadFile(from)
	if err != nil {
		t.Fatalf("the pinned hatch is not installed: run task tools: %v", err)
	}
	bin := filepath.Join(dir, ".tools", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	filestest.WriteProgram(t, filepath.Join(bin, filepath.Base(from)), body)
}

// hooksTaskIn runs the pinned task in dir with args and extra in the environment,
// and returns what it printed and whether it succeeded. The system's git config
// is switched off with GIT_CONFIG_NOSYSTEM: hatch refuses GIT_CONFIG_SYSTEM,
// which taskWith sets. hatch builds the pinned hatch with an environment of its
// own that drops GOMODCACHE, and the test's home holds no modules, so GOPROXY,
// which hatch hands on, names the downloads of the run's module cache: no network.
func hooksTaskIn(t *testing.T, dir string, extra []string, args ...string) (string, bool) {
	t.Helper()
	env := append(append(configtest.Inherited(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GOPROXY="+moduleProxy(t)), extra...)
	began := time.Now() //nolint:forbidigo // a diagnostic on a red branch, never merged
	res, err := proc.Run(t.Context(), proc.Cmd{
		Path:      pinnedTask(t),
		Args:      args,
		Dir:       dir,
		Env:       env,
		Timeout:   5 * time.Minute,
		MaxOutput: 4 << 20,
		Drain:     10 * time.Second,
	})
	var seen []string
	for _, e := range env {
		for _, k := range []string{"GOCACHE=", "HOME=", "GOMODCACHE=", "GOFLAGS=", "TMPDIR=", "GOPATH="} {
			if strings.HasPrefix(e, k) {
				seen = append(seen, e)
			}
		}
	}
	t.Errorf("DIAG task %v took %s (code %d, err %v); child env: %v", args, time.Since(began).Round(time.Millisecond), res.Code, err, seen)
	return string(res.Stdout) + string(res.Stderr), err == nil && res.Code == 0
}

// moduleProxy is the run's module cache as a proxy of files, the form go reads
// on every system.
func moduleProxy(t *testing.T) string {
	t.Helper()
	cache := os.Getenv("GOMODCACHE")
	if cache == "" {
		t.Fatal("GOMODCACHE is unset: the test environment pins it")
	}
	path := filepath.ToSlash(filepath.Join(cache, "cache", "download"))
	return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(path, "/")}).String()
}

// hooksPathOf is the core.hooksPath of the repository at dir, "" when unset.
func hooksPathOf(t *testing.T, dir string) string {
	t.Helper()
	out, _ := hooksGit(t, dir, "config", "--get", "core.hooksPath")
	return strings.TrimSpace(out)
}

// installedIn is whether v names the install in the git dir of a clone.
func installedIn(v string) bool {
	return filepath.IsAbs(v) && strings.HasSuffix(filepath.ToSlash(v), "/.git/hatch-hooks")
}

// TestTaskHooksArmsAFreshCloneAndTaskArmedIsRedUntilItDoes: task armed is red
// before task hooks; task hooks points core.hooksPath at the install in the
// git dir, and task armed is green after. A hook of the install edited by hand
// turns task armed red, naming it, and task hooks puts it back. A clone armed
// the earlier way, at the tracked hooks/, is red and is moved to the install.
func TestTaskHooksArmsAFreshCloneAndTaskArmedIsRedUntilItDoes(t *testing.T) {
	t.Parallel()
	dir := hooksClone(t)
	if out, ok := hooksTaskIn(t, dir, nil, "armed"); ok || !saidLine(out, "hatch hook armed: not armed: core.hooksPath is unset") {
		t.Fatalf("task armed in an unarmed clone was not red saying so\n%s", out)
	}
	mustGit(t, dir, "config", "core.hooksPath", "hooks")
	if out, ok := hooksTaskIn(t, dir, nil, "armed"); ok || !saidLine(out, "hatch hook armed: not armed: ") {
		t.Errorf("task armed at the tracked hooks/ was not red\n%s", out)
	}
	if out, ok := hooksTaskIn(t, dir, nil, "hooks"); !ok {
		t.Fatalf("task hooks: %s", out)
	}
	path := hooksPathOf(t, dir)
	if !installedIn(path) {
		t.Fatalf("task hooks set core.hooksPath to %q, want the install in the git dir", path)
	}
	if out, ok := hooksTaskIn(t, dir, nil, "armed"); !ok {
		t.Fatalf("task armed after task hooks: %s", out)
	}
	hook := filepath.Join(path, "pre-push")
	body, err := os.ReadFile(hook)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteProgram(t, hook, append(body, "exit 0\n"...))
	if out, ok := hooksTaskIn(t, dir, nil, "armed"); ok || !saidLine(out, "hatch hook armed: not armed: ") || !strings.Contains(out, "hatch-hooks/pre-push is not") {
		t.Errorf("task armed over a hand-edited installed hook was not red naming it\n%s", out)
	}
	if out, ok := hooksTaskIn(t, dir, nil, "hooks"); !ok {
		t.Fatalf("task hooks twice: %s", out)
	}
	if out, ok := hooksTaskIn(t, dir, nil, "armed"); !ok {
		t.Errorf("task armed after the second task hooks: %s", out)
	}
}

// TestAWorktreeAtABranchRunsNoneOfThatBranchsHooks: a branch whose hooks/
// holds a post-checkout that writes a marker leaves no marker when a worktree
// is added at it, or it is checked out, in an armed clone. The control: with
// core.hooksPath at the tracked hooks/, checking it out writes the marker.
func TestAWorktreeAtABranchRunsNoneOfThatBranchsHooks(t *testing.T) {
	t.Parallel()
	dir := hooksClone(t)
	marker := filepath.Join(t.TempDir(), "ran")
	mustGit(t, dir, "checkout", "-q", "-b", "planted")
	shebang, _, _ := strings.Cut(read(t, "hooks/pre-commit"), "\n") // the line git already runs this repository's hooks by
	filestest.WriteProgram(t, filepath.Join(dir, "hooks", "post-checkout"), []byte(shebang+"\necho ran > '"+filepath.ToSlash(marker)+"'\n"))
	mustGit(t, dir, "add", "hooks/post-checkout")
	mustGit(t, dir, "update-index", "--chmod=+x", "hooks/post-checkout")
	mustGit(t, dir, "commit", "-q", "-m", "planted")
	mustGit(t, dir, "checkout", "-q", "main")
	if out, ok := hooksTaskIn(t, dir, nil, "hooks"); !ok {
		t.Fatalf("task hooks: %s", out)
	}
	installed := hooksPathOf(t, dir)
	mustGit(t, dir, "worktree", "add", "-q", "--detach", filepath.Join(t.TempDir(), "armed"), "planted")
	mustGit(t, dir, "checkout", "-q", "planted")
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("a worktree add or a checkout at the branch ran its post-checkout in a clone armed at %s: %v", installed, err)
	}
	mustGit(t, dir, "checkout", "-q", "main")
	mustGit(t, dir, "config", "core.hooksPath", "hooks")
	// The control checks the branch out here: git looks a relative hooks path up from
	// where it was started, so a worktree add from main finds no hook of the branch.
	mustGit(t, dir, "checkout", "-q", "planted")
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("the control: at the tracked hooks/ the branch's post-checkout did not run, so the plant proves nothing: %v", err)
	}
}

// TestAPlantedOtherHooksPathIsRefusedAndNeverReplaced: a clone whose
// core.hooksPath is another folder is red under task armed, and task hooks
// leaves it as it is and says why.
func TestAPlantedOtherHooksPathIsRefusedAndNeverReplaced(t *testing.T) {
	t.Parallel()
	dir := hooksClone(t)
	mustGit(t, dir, "config", "core.hooksPath", "/elsewhere")
	if out, ok := hooksTaskIn(t, dir, nil, "armed"); ok || !saidLine(out, "hatch hook armed: not armed: ") || !strings.Contains(out, "/elsewhere") {
		t.Errorf("task armed with another path was not red naming it\n%s", out)
	}
	if out, ok := hooksTaskIn(t, dir, nil, "hooks"); ok || !saidLine(out, "hatch hook arm: refused: core.hooksPath is already") {
		t.Errorf("task hooks over another path was not refused\n%s", out)
	}
	if got := hooksPathOf(t, dir); got != "/elsewhere" {
		t.Errorf("task hooks changed the planted path to %q", got)
	}
}

// TestBothHooksAreCommittedAsPrograms: arm installs each hook with the mode
// origin/main commits it with and refuses only a pre-push that is no program,
// so this repository holds both at 100755.
func TestBothHooksAreCommittedAsPrograms(t *testing.T) {
	t.Parallel()
	lines := strings.Split(strings.TrimSpace(mustGit(t, root, "ls-files", "-s", "hooks/pre-commit", "hooks/pre-push")), "\n")
	if len(lines) != 2 {
		t.Fatalf("git lists %q, want the two hooks", lines)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "100755 ") {
			t.Errorf("a hook is not committed as a program, so git would skip it: %s", line)
		}
	}
}

// TestTaskHooksAndArmedEachRunOneCommandAndTakeNoVariable: each task is one
// hatch command, a literal, in a task with no vars, no requires and no
// template, so no command line, environment or .env picks what is armed.
func TestTaskHooksAndArmedEachRunOneCommandAndTakeNoVariable(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"hooks": "- cmd: .tools/bin/hatch hook arm --tool tools/go.mod",
		"armed": "- cmd: .tools/bin/hatch hook armed --tool tools/go.mod",
	} {
		section := taskSection(t, name)
		var cmds []string
		for line := range strings.SplitSeq(section, "\n") {
			if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "- ") {
				cmds = append(cmds, trimmed)
			}
		}
		if len(cmds) != 1 || cmds[0] != want {
			t.Errorf("the %s task runs %q, want exactly %q", name, cmds, want)
		}
		for _, key := range []string{"\n    vars:", "\n    requires:", "\n    env:", "\n    dotenv:", "\n    deps:", "\n    dir:", "{{"} {
			if strings.Contains(section, key) {
				t.Errorf("the %s task has %q: it takes nothing from a caller", name, strings.TrimSpace(key))
			}
		}
	}
}

// TestNoVariableOfTheCommandLineOrTheEnvironmentPointsTaskHooksOrArmedAtAnotherRepository:
// ROOT_DIR=<another repo> on the command line arms the clone the Taskfile is
// in, never the other one; a GIT_DIR or GIT_CONFIG variable is refused and
// nothing is armed; and a run from a folder below the clone's top is refused.
func TestNoVariableOfTheCommandLineOrTheEnvironmentPointsTaskHooksOrArmedAtAnotherRepository(t *testing.T) {
	t.Parallel()
	t.Run("ROOT_DIR names another repository", func(t *testing.T) {
		t.Parallel()
		here, other := hooksClone(t), hooksClone(t)
		if out, ok := hooksTaskIn(t, here, nil, "hooks", "ROOT_DIR="+other); !ok {
			t.Fatalf("task hooks ROOT_DIR=other failed\n%s", out)
		}
		if got := hooksPathOf(t, other); got != "" {
			t.Errorf("task hooks ROOT_DIR=%s armed the other repository: core.hooksPath is %q", other, got)
		}
		if got := hooksPathOf(t, here); !installedIn(got) {
			t.Errorf("task hooks ROOT_DIR=other left the clone it ran in with core.hooksPath %q", got)
		}
		if out, ok := hooksTaskIn(t, other, nil, "armed", "ROOT_DIR="+here); ok {
			t.Errorf("task armed ROOT_DIR=<an armed repository> was green in an unarmed clone\n%s", out)
		}
	})
	for _, name := range []string{"GIT_DIR", "GIT_CONFIG", "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS"} {
		t.Run(name+" is set", func(t *testing.T) {
			t.Parallel()
			here, other := hooksClone(t), hooksClone(t)
			value := map[string]string{
				"GIT_DIR":               filepath.Join(other, ".git"),
				"GIT_CONFIG":            filepath.Join(other, ".git", "config"),
				"GIT_CONFIG_COUNT":      "0",
				"GIT_CONFIG_PARAMETERS": "'user.name=Alex'",
			}[name]
			env := []string{name + "=" + value}
			if out, ok := hooksTaskIn(t, here, env, "hooks"); ok || !saidLine(out, "hatch hook arm: refused: "+name+" is set") {
				t.Errorf("task hooks with %s set was not refused naming it\n%s", name, out)
			}
			if a, b := hooksPathOf(t, here), hooksPathOf(t, other); a != "" || b != "" {
				t.Errorf("a refused task hooks armed a repository: here %q, other %q", a, b)
			}
			if out, ok := hooksTaskIn(t, here, env, "armed"); ok || !saidLine(out, "hatch hook armed: refused: "+name+" is set") {
				t.Errorf("task armed with %s set was not refused naming it\n%s", name, out)
			}
		})
	}
	t.Run("run from below the top level", func(t *testing.T) {
		t.Parallel()
		here := hooksClone(t)
		sub := filepath.Join(here, "sub")
		placeHatch(t, sub)
		args := []string{"--taskfile", filepath.Join(here, "Taskfile.yml"), "--dir", sub}
		if out, ok := hooksTaskIn(t, here, nil, append(args, "hooks")...); ok || !saidLine(out, "hatch hook arm: refused: git's top level here") {
			t.Errorf("task hooks from a folder below the top was not refused\n%s", out)
		}
		if got := hooksPathOf(t, here); got != "" {
			t.Errorf("a refused task hooks armed the clone: core.hooksPath %q", got)
		}
		if out, ok := hooksTaskIn(t, here, nil, append(args, "armed")...); ok {
			t.Errorf("task armed from a folder below the top was green\n%s", out)
		}
	})
}

// saidLine is whether a line of out begins with prefix. A program's own message
// comes on a line of its own; go-task also echoes the command before it runs,
// and no echoed line begins with a message.
func saidLine(out, prefix string) bool {
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
