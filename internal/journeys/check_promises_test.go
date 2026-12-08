package journeys

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-proc/sandbox"
	"github.com/birdtable/go-testkit/fake"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The promises of check below a pin (S57, A20, S14, S1; architecture §13 and
// §19 item 2), held on the built binary over the text it writes: with the
// network blocked it answers as with the network open, two runs over one tree
// answer byte for byte the same, a project that cannot be read never ends
// done, and it starts no linter. Each runs the repository project of
// check_repo_test.go with a name of the list planted, so every run has a
// finding to say and ends 1 under --fail-on names.

// promiseArgs is the check each promise runs.
func promiseArgs() []string { return []string{"check", "--fail-on", "names"} }

// promiseProject is repoProject with the names check's finding planted.
func promiseProject(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env = repoProject(t)
	for _, c := range repoCases() {
		if c.kind == "names" {
			c.plant(t, dir, env)
			return dir, env
		}
	}
	t.Fatal("repoCases has no names case")
	return "", nil
}

// answer is one run's bytes as written, with no mask: what two runs are
// held to be the same in.
type answer struct {
	stdout, stderr []byte
	code           int
}

// answerOf runs c and keeps what it wrote and its exit code.
func answerOf(t *testing.T, c *exec.Cmd) answer {
	t.Helper()
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	code := 0
	if err := c.Run(); err != nil {
		ee, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			t.Fatalf("could not run %s: %v", c.Path, err)
		}
		code = ee.ExitCode()
	}
	return answer{stdout: out.Bytes(), stderr: errb.Bytes(), code: code}
}

// same is whether a and b are the same answer, byte for byte.
func (a answer) same(b answer) bool {
	return a.code == b.code && bytes.Equal(a.stdout, b.stdout) && bytes.Equal(a.stderr, b.stderr)
}

func (a answer) String() string {
	return "exit " + strconv.Itoa(a.code) + "\n--- stdout\n" + string(a.stdout) + "--- stderr\n" + string(a.stderr)
}

// heldToTheFinding fails t unless a is check's answer on the planted name:
// exit 1, the names check listed. A promise held over an answer that never
// reached the project would hold of nothing.
func heldToTheFinding(t *testing.T, what string, a answer) {
	t.Helper()
	if a.code != 1 || !bytes.Contains(a.stdout, []byte("names")) {
		t.Errorf("%s: want exit 1 with the names finding listed, got %s", what, a)
	}
}

// TestCheckWithTheNetworkBlockedAnswersAsWithItOpen: the built binary, run
// behind gragas-dev's blocked child (go-proc's sandbox, the block the start
// tests use; blocked_test.go proves the child refuses the network), answers
// byte for byte as the same check with the network open. Where the host
// gives no block, the blocked child is refused by name and check never runs.
// Risk: a check that reaches the network, so its answer moves with what a
// host or a mirror says, or that fails where no network is.
func TestCheckWithTheNetworkBlockedAnswersAsWithItOpen(t *testing.T) {
	t.Parallel()
	dev := buildGate(t).dev
	dir, env := promiseProject(t)
	open := answerOf(t, command(t, dir, env, promiseArgs()...))
	blocked := answerOf(t, commandOf(t, dev, dir, env, append([]string{blockWord, "--", gragasBin(t)}, promiseArgs()...)...))
	if _, err := sandbox.Check(sandbox.Folders{}, ""); err != nil {
		if !errors.Is(err, sandbox.ErrNoBlock) {
			t.Fatalf("sandbox.Check: %v, want a block or ErrNoBlock", err)
		}
		if len(blocked.stdout) != 0 || !bytes.Contains(blocked.stderr, []byte(theBlockedChild)) {
			t.Errorf("with no block here (%v), the blocked child said %s; want it refused by name, and check not run", err, blocked)
		}
		return
	}
	heldToTheFinding(t, "the network open", open)
	if !blocked.same(open) {
		t.Errorf("check with the network blocked answered\n%s\nand with it open\n%s", blocked, open)
	}
}

// TestTwoChecksOfOneTreeAnswerByteForByteTheSame: the built binary, run twice
// over one tree in one environment, writes the same bytes and ends on the
// same code both times (S57, A20).
// Risk: an answer that holds a time, an order a map gave, or a run's own
// number, so a gate that compares two answers sees a change where none is.
func TestTwoChecksOfOneTreeAnswerByteForByteTheSame(t *testing.T) {
	t.Parallel()
	dir, env := promiseProject(t)
	first := answerOf(t, command(t, dir, env, promiseArgs()...))
	second := answerOf(t, command(t, dir, env, promiseArgs()...))
	heldToTheFinding(t, "the first run", first)
	if !first.same(second) {
		t.Errorf("two checks of one tree answered\n%s\nand\n%s", first, second)
	}
}

// TestACheckThatCannotReadTheProjectNeverEndsDone: the built binary, below a
// project with no pin, a lock that cannot be read or is not YAML, a pin that
// is not YAML, or a rule file of the pinned book that is not YAML, ends on
// the code that says it could not judge the project, naming why, and never 0.
// With no pin and no book there is nothing check reads: it is refused, exit
// 5, naming the pin it looked for. Each other case is not ready, exit 4.
// Risk: a check that passes a project it could not read, so a removed pin or
// a broken lock turns the gate green.
func TestACheckThatCannotReadTheProjectNeverEndsDone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		plant func(t *testing.T, dir string)
		code  int
		says  []string
	}{
		{"no pin", func(t *testing.T, dir string) {
			t.Helper()
			removeAll(t, filepath.Join(dir, ".gragas", "pin.yaml"), filepath.Join(dir, "book"))
		}, 5, []string{"refused", ".gragas/pin.yaml"}},
		{"a pin that is not YAML", func(t *testing.T, dir string) {
			t.Helper()
			filestest.WriteFile(t, filepath.Join(dir, ".gragas", "pin.yaml"), []byte("rulebook: [\n"))
		}, 4, []string{"not ready", "pin.yaml"}},
		{"a lock that cannot be read", func(t *testing.T, dir string) {
			t.Helper()
			if err := os.Mkdir(filepath.Join(dir, ".gragas", "lock.yaml"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, 4, []string{"not ready", "lock.yaml"}},
		{"a lock that is not YAML", func(t *testing.T, dir string) {
			t.Helper()
			filestest.WriteFile(t, filepath.Join(dir, ".gragas", "lock.yaml"), []byte("rulebook: [\n"))
		}, 4, []string{"not ready", "lock.yaml"}},
		{"a rule file that is not YAML", func(t *testing.T, dir string) {
			t.Helper()
			filestest.WriteFile(t, filepath.Join(dir, "book", "language", "go", "rules", "errors.yaml"), []byte("format: 3\nrules: [\n"))
		}, 4, []string{"not ready"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, env := repoProject(t)
			tc.plant(t, dir)
			r := run(t, dir, env, promiseArgs()...)
			if r.code == 0 {
				t.Fatalf("%s: check ended done, exit 0\n%s%s", tc.name, r.stdout, r.stderr)
			}
			said := flat(r.stdout + r.stderr)
			if r.code != tc.code {
				t.Errorf("%s: exit %d, want %d\n%s%s", tc.name, r.code, tc.code, r.stdout, r.stderr)
			}
			for _, w := range tc.says {
				if !strings.Contains(said, w) {
					t.Errorf("%s: the answer lacks %q\n%s%s", tc.name, w, r.stdout, r.stderr)
				}
			}
		})
	}
}

// removeAll removes each path, a file or a folder and all it holds.
func removeAll(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil {
			t.Fatal(err)
		}
	}
}

// TestCheckStartsNoLinter: the process audit. Every program the built binary
// may start is a stand-in that writes its name to one log before it does
// anything: git, which the settings name and which then runs as the real
// git, and a linter the settings' tool-paths place for the project's root,
// which only logs. check runs to its answer, and the log names git alone:
// the linter never started. A linter is verify's to run, not check's.
// Risk: a check that runs a tool to read its config or its findings, so its
// answer waits on, and moves with, a program on the machine.
func TestCheckStartsNoLinter(t *testing.T) {
	t.Parallel()
	dir, env := promiseProject(t)
	log := filepath.Join(filestest.Private(t), "children")
	programs := filestest.Private(t)
	git := fake.Program(t, programs, "git", fake.AppendFile(log, "git\n"), fake.Exec(configtest.Git(t)))
	linter := fake.Program(t, programs, "standin", fake.AppendFile(log, "standin\n"), fake.Exit(0))
	settings := "version: 1\nprograms:\n  git: " + strconv.Quote(git) + "\ntool-paths:\n  " + strconv.Quote(rootName(t, dir)) + ":\n    standin@1.4.2: " + strconv.Quote(linter) + "\n"
	filestest.WriteFile(t, env["GRAGAS_CONFIG"], []byte(settings))
	heldToTheFinding(t, "the audited check", answerOf(t, command(t, dir, env, promiseArgs()...)))
	b, err := os.ReadFile(log)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for child := range strings.FieldsSeq(string(b)) {
		if child != "git" {
			t.Errorf("check started %s; the children it started: %q", child, strings.Fields(string(b)))
		}
	}
}
