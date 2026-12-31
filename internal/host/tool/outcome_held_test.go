package tool_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/port"
)

// codeFile is a held child's code file holding said, open.
func codeFile(t *testing.T, said string) *os.File {
	t.Helper()
	name := filepath.Join(testenv.TempDir(t), "code")
	if err := os.WriteFile(name, []byte(said), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// printed is what a held run go-proc ended had printed by then.
func printed() proc.Result {
	return proc.Result{Code: -1, Stdout: []byte("held-text-out"), Stderr: []byte("held-text-err")}
}

// TestAHeldRunItsDeadlineEndsBeforeItArmsIsToldAsTheDeadline: a held run that
// go-proc ended at its deadline or its memory bound while its code file was
// empty is told as that end, with no output of the run.
// Risk: a slow start is told as a tool that was not started, with a fix for a
// fault it does not have, or what the held child printed is taken for the
// tool's answer.
func TestAHeldRunItsDeadlineEndsBeforeItArmsIsToldAsTheDeadline(t *testing.T) {
	t.Parallel()
	escaped := proc.Ended{Why: proc.WhyEscaped}
	for name, c := range map[string]struct {
		version bool
		err     error
		why     string
		says    []string
	}{
		"a step's deadline": {err: proc.Ended{Why: proc.WhyDeadline}, why: tool.EndedDeadline, says: []string{
			"ran past its deadline of 1m0s before it had started behind the block, so its run was ended; run the command again"}},
		"a version run's deadline": {version: true, err: proc.Ended{Why: proc.WhyDeadline}, why: tool.EndedDeadline, says: []string{
			"ran past its deadline of 1m0s when asked its version behind the block, before it had started there"}},
		"a deadline and a process outside the tree": {err: errors.Join(proc.Ended{Why: proc.WhyDeadline}, escaped), why: tool.EndedDeadline,
			says: []string{"before it had started behind the block", "a process outside its tree still holds its output"}},
		"a memory bound": {err: proc.Ended{Why: proc.WhyLimit}, why: tool.EndedMemory, says: []string{
			"before it had started behind the block", "not the tool"}},
	} {
		tl := tool.New(tool.Config{})
		out, err := tool.HeldEndOf(tl, t.Context(), c.version, codeFile(t, ""), printed(), c.err)
		e, ok := errors.AsType[*tool.Ended](err)
		if !ok || e.Why != c.why {
			t.Errorf("%s: %v, want it ended at its %s", name, err, c.why)
			continue
		}
		for _, want := range c.says {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q, want it to hold %q", name, err, want)
			}
		}
		if out.Code != -1 || len(out.Stdout) != 0 || len(out.Stderr) != 0 || strings.Contains(err.Error(), "held-text") || strings.Contains(err.Error(), "install") {
			t.Errorf("%s: code %d, output %q and %q, %q; want none of the held run's", name, out.Code, out.Stdout, out.Stderr, err)
		}
		if ran := tl.Ran(); len(ran) != 1 || ran[0].Held != tool.HeldNotStarted || ran[0].Ended != c.why {
			t.Errorf("%s: recorded %+v, want one run, not started, ended at its %s", name, ran, c.why)
		}
	}
}

// TestAHeldRunEndedAtItsCapBeforeItArmsIsNoResultOfAStep: a step's held run
// that go-proc ended at its cap while its code file was empty stays an error,
// through the step's own making of a result.
// Risk: a step takes a run ended at its cap for a run, cut, so a tool that
// never started reaches the plugin as one that ran.
func TestAHeldRunEndedAtItsCapBeforeItArmsIsNoResultOfAStep(t *testing.T) {
	t.Parallel()
	root := configtest.Root(t, testenv.TempDir(t))
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for name, c := range map[string]struct {
		ctx context.Context
		is  error
	}{"alone": {ctx: t.Context()}, "with a cancel": {ctx: cancelled, is: context.Canceled}} {
		tl := tool.New(tool.Config{})
		out, err := tool.HeldEndOf(tl, c.ctx, false, codeFile(t, ""), printed(), proc.Ended{Why: proc.WhyCap})
		res, err := tool.StepResultOf(root, out, err)
		if err == nil || res.Cut != nil || res.Stdout != nil {
			t.Errorf("%s: result %+v, error %v; want an error and no result", name, res, err)
		}
		if c.is != nil && !errors.Is(err, c.is) {
			t.Errorf("%s: %v, want %v", name, err, c.is)
		}
		if ran := tl.Ran(); len(ran) != 1 || ran[0].Held != tool.HeldNotStarted {
			t.Errorf("%s: recorded %+v, want one run, not started", name, ran)
		}
	}
}

// TestAHeldRunWhoseChildAnsweredKeepsItsAnswer: a child that wrote to its
// code file gave its own reason, and one that could not set the block is the
// sandbox missing, whatever ended the run; a file that cannot be read is not
// an empty one.
// Risk: the child's cause is hidden behind an end of go-proc's, and the person
// is sent to look for a slow machine.
func TestAHeldRunWhoseChildAnsweredKeepsItsAnswer(t *testing.T) {
	t.Parallel()
	res := proc.Result{Code: -1, Stderr: []byte("its own reason")}
	deadline := proc.Ended{Why: proc.WhyDeadline}
	closed := codeFile(t, "")
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		code *os.File
		is   error
	}{
		"not started":   {code: codeFile(t, string(exit.HeldNotStarted))},
		"another byte":  {code: codeFile(t, "x")},
		"no block":      {code: codeFile(t, string(exit.HeldNoBlock)), is: port.ErrStepNotReady},
		"an unread one": {code: closed},
	} {
		_, err := tool.HeldEndOf(tool.New(tool.Config{}), t.Context(), false, c.code, res, deadline)
		if _, ended := errors.AsType[*tool.Ended](err); ended || err == nil || !strings.Contains(err.Error(), "its own reason") {
			t.Errorf("%s: %v, want the child's answer", name, err)
		}
		if c.is != nil && !errors.Is(err, c.is) {
			t.Errorf("%s: %v, want %v", name, err, c.is)
		}
	}
}

// TestAHeldRunThatDidNotArmIsAnErrorWhateverEndedIt: every way go-proc can say
// a run ended, with the code file empty, answers an error.
// Risk: an end that is no error counts a tool that never started.
func TestAHeldRunThatDidNotArmIsAnErrorWhateverEndedIt(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]error{
		"exit 0":               nil,
		"another exit":         &exec.ExitError{},
		"the cap":              proc.Ended{Why: proc.WhyCap},
		"the cap and deadline": errors.Join(proc.Ended{Why: proc.WhyCap}, proc.Ended{Why: proc.WhyDeadline}),
		"the deadline":         proc.Ended{Why: proc.WhyDeadline},
		"the memory bound":     proc.Ended{Why: proc.WhyLimit},
		"an escaped process":   proc.Ended{Why: proc.WhyEscaped},
		"an error of another":  fs.ErrPermission,
	} {
		if _, err := tool.HeldEndOf(tool.New(tool.Config{}), t.Context(), false, codeFile(t, ""), printed(), end); err == nil {
			t.Errorf("%s: no error, want one", name)
		}
	}
}
