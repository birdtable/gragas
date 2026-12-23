package tool_test

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-proc/proc"

	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// failedStart is what go-proc answers for a program the system cannot start:
// a refusal that holds the system's own failure.
func failedStart() error {
	return errors.Join(proc.ErrRefused, &fs.PathError{Op: "fork/exec", Path: "/tools/lint-b", Err: fs.ErrPermission})
}

// TestARefusalWithNoFailedStartStaysARefusal: each refusal of go-proc that
// is no failed start is told as one, the one of a run this system cannot hold
// too, which has the start's error in it.
//
// Risk: the refusal of a batch file, say, loses the line that mends it.
func TestARefusalWithNoFailedStartStaysARefusal(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tool string
		err  error
	}{
		"a batch file":                  {"lint-a", proc.ErrBatch},
		"not a program file":            {"lint-a", proc.ErrNotProgram},
		"a path with = in it":           {"lint=a", proc.ErrRefused},
		"a set-up that failed":          {"lint-a", fmt.Errorf("%w: made up", proc.ErrRefused)},
		"a run this system cannot hold": {"lint-a", errors.Join(proc.ErrNotHeld, failedStart())},
		"a set-up that read no file":    {"lint-a", errors.Join(proc.ErrRefused, &fs.PathError{Op: "open", Path: "/x", Err: fs.ErrPermission})},
	} {
		tl := tool.New(tool.Config{})
		_, err := tool.OutcomeOf(tl, t.Context(), c.tool, 0, proc.Result{Code: -1}, c.err)
		var refusal *tool.Refused
		if !errors.As(err, &refusal) || !errors.Is(err, port.ErrRefused) {
			t.Errorf("%s: %v, want a refusal", name, err)
		}
	}
}

// TestAProgramThatIsThereAndCannotStartIsNotARefusedRun: a step whose program
// is there and that no system can start ends in the system's own line, with
// no exit code of a tool, and is not told as a refused run: nothing about it
// is a setting's or a grant's to mend. Plain and held, where the program that
// does not start is gragas itself, started again.
//
// Risk: a broken install is told as a fault of gragas to report.
func TestAProgramThatIsThereAndCannotStartIsNotARefusedRun(t *testing.T) {
	t.Parallel()
	broken := func(path string) string {
		filestest.WriteProgram(t, path, []byte("not a program\n"))
		return path
	}
	check := func(what string, r port.StepRunner, tl *tool.Tool) {
		t.Helper()
		_, err := stepRunOf(t, r)
		var refusal *tool.Refused
		if err == nil || errors.Is(err, port.ErrRefused) || errors.As(err, &refusal) {
			t.Errorf("%s: %T %v, want the start's failure and no refusal", what, err, err)
		} else if line := err.Error(); !strings.HasPrefix(line, "fork/exec ") || strings.Contains(line, "refused") {
			t.Errorf("%s: %q, want the system's line alone", what, line)
		}
		if ran := tl.Ran(); len(ran) == 0 || ran[len(ran)-1].Code != -1 {
			t.Errorf("%s: recorded %+v, want a last run with no exit code", what, ran)
		}
	}

	s, tl, prog := steps(t, model.Isolated, plugin.LevelIsolated, &notes{})
	r := bind(t, tl, s)
	broken(prog)
	check("plain", r, tl)

	root := private(t)
	held := program(t, private(t)+"/lint-a", answering())
	self := broken(filepath.Join(private(t), filepath.Base(held)))
	tl = tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": held}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self})
	s = plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
		Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
	check("held", bind(t, tl, s), tl)
}
