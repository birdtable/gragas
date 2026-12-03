package tool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// The held child of these tests is this test binary, started as gragas's own
// (tool.Config.Self) with exit.HeldWord: it reads the argv as the product's
// child does and answers on the code file as the mode file in its first
// read-write folder says, with no kernel block. "armed" writes exit.HeldArmed
// and runs the tool, as the exec does; every other mode writes what it names
// and runs nothing. It keeps the argv it was given beside the mode file, so a
// test reads the folders the step was held to. With exit.ProbeWord it is the
// start check's program, as cmd/gragas's.
const (
	fakeMode = "fake-mode"
	fakeHeld = "fake-held.json"
)

// fakeAnswer is the code file content the fake child leaves in mode, and
// whether the mode is one it knows.
func fakeAnswer(mode string) (string, bool) {
	switch mode {
	case "armed":
		return string(exit.HeldArmed), true
	case "no block":
		return string(exit.HeldNoBlock), true
	case "not started", "lies":
		return string(exit.HeldNotStarted), true
	case "empty":
		return "", true
	case "extra":
		return string(exit.HeldArmed) + string(exit.HeldArmed), true
	case "unknown":
		return "Z", true
	}
	return "", false
}

// heldChild is this test binary started as the held child or the probe; ok
// is false for any other start.
func heldChild() (code int, ok bool) {
	if len(os.Args) < 2 {
		return 0, false
	}
	switch os.Args[1] {
	case exit.ProbeWord:
		if len(os.Args) != 3 {
			return exit.Usage, true
		}
		fmt.Println(os.Args[2])
		return exit.Done, true
	case exit.HeldWord:
		return fakeChild(os.Args[2:]), true
	}
	return 0, false
}

// fakeTempName is whether n is one of proc.TempEnv's names, as the held
// child's own predicate answers.
func fakeTempName(n string) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	env, err := proc.TempEnv(self)
	return err == nil && slices.Contains(env, n+"="+self)
}

func fakeChild(args []string) int {
	h, err := exit.ParseHeld(args, func(p string) bool { return filepath.IsAbs(p) && filepath.Clean(p) == p }, fakeTempName)
	if err != nil || len(h.ReadWrite) == 0 {
		fmt.Fprintln(os.Stderr, "fake held child:", err)
		return exit.Usage
	}
	first := h.ReadWrite[0]
	if b, err := json.Marshal(h); err == nil {
		_ = os.WriteFile(filepath.Join(first, fakeHeld), b, 0o600)
	}
	mode := "armed"
	if b, err := os.ReadFile(filepath.Join(first, fakeMode)); err == nil {
		mode = strings.TrimSpace(string(b))
	}
	answer, known := fakeAnswer(mode)
	if !known {
		fmt.Fprintln(os.Stderr, "fake held child: no mode", mode)
		return exit.Usage
	}
	code, err := os.OpenFile(h.Code, os.O_WRONLY, 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake held child:", err)
		return exit.Usage
	}
	_, werr := code.WriteString(answer)
	if err := errors.Join(werr, code.Close()); err != nil {
		fmt.Fprintln(os.Stderr, "fake held child:", err)
		return exit.Failed
	}
	switch mode {
	case "armed":
		// The exec, as near as a test comes without the block: the tool with
		// the argv's words, this process's environment and its stdio.
		res, err := proc.Run(context.Background(), proc.Cmd{Path: h.Path, Args: h.Args, Env: os.Environ(),
			Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Timeout: time.Minute, MaxOutput: 1 << 20, Drain: 10 * time.Second})
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake held child:", err)
			return exit.Failed
		}
		return res.Code
	case "no block":
		fmt.Fprintln(os.Stderr, "gragas held-run: landlock: this kernel has no Landlock")
	case "lies":
		// Words that say the tool ran, on both streams, and a code of
		// success: the code file decides, and says not started.
		fmt.Println("armed")
		fmt.Fprintln(os.Stderr, "gragas held-run: armed, the tool ran behind the block")
		return exit.Done
	default:
		fmt.Fprintln(os.Stderr, "gragas held-run: the block returned")
	}
	return exit.Failed
}

// beneath is whether p is the folder d or a path below it, by name: p's
// path from d climbs out of it by no "..".
func beneath(d, p string) bool {
	rel, err := filepath.Rel(d, p)
	if err != nil {
		return false
	}
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	return first != ".."
}

// self is this test binary, absolute and clean: the held runs' Self.
func self(t *testing.T) string {
	t.Helper()
	p, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(p)
}

// heldStep is a project, a program lint-a that says lint-a 1.2.3 for
// --version and otherwise logs its arguments to a mark outside every folder
// and prints "tool ran", and a sandboxed scope over them with a tool whose
// Self is this test binary and whose Home is home ("" for a run's own). It
// answers the bound runner, the tool, the scope and the mark.
func heldStep(t *testing.T, home string) (port.StepRunner, *tool.Tool, plugin.Scope, string) {
	t.Helper()
	root, mark := private(t), private(t)+"/ran"
	prog := program(t, private(t)+"/lint-a", answering(configtest.LogArgs(mark), configtest.Out("tool ran\n")))
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t), Home: home})
	s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
		Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
	return bind(t, tl, s), tl, s, mark
}

// setMode makes the fake child of a run in dir answer as mode.
func setMode(t *testing.T, dir, mode string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(filepath.FromSlash(dir), fakeMode), []byte(mode), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lastHeld is the Held of the last run tl recorded, or the test's end.
func lastHeld(t *testing.T, tl *tool.Tool) string {
	t.Helper()
	ran := tl.Ran()
	if len(ran) == 0 {
		t.Fatal("no run was recorded")
	}
	return ran[len(ran)-1].Held
}

// TestAHeldStepRunsTheToolOnlyWhenTheCodeFileSaysArmed: a step at the
// sandboxed level is started as gragas's own binary; its tool's output is
// the step's only when the code file holds armed and nothing else. Risk: a
// cell recorded as sandboxed whose tool ran with no block.
func TestAHeldStepRunsTheToolOnlyWhenTheCodeFileSaysArmed(t *testing.T) {
	t.Parallel()
	r, tl, _, mark := heldStep(t, "")
	res, err := stepRunOf(t, r, "--fix")
	if err != nil {
		t.Fatalf("an armed held run = %v", err)
	}
	if got := text(t, res.Stdout); !strings.Contains(got, "tool ran") || res.Exit == nil || *res.Exit != exit.Done {
		t.Errorf("an armed held run's stdout %q, exit %v; want the tool's, exit 0", got, res.Exit)
	}
	if !fileThere(mark) {
		t.Error("the tool did not run")
	}
	if got := lastHeld(t, tl); got != tool.HeldArmed {
		t.Errorf("Ran.Held = %q, want %q", got, tool.HeldArmed)
	}
	if ran := tl.Ran(); !slices.Contains(ran[len(ran)-1].Argv, "--fix") {
		t.Errorf("the run is recorded as %q, want the tool's argv", ran[len(ran)-1].Argv)
	}
}

// TestAHeldStepTheBlockCouldNotHoldIsTheSandboxMissing: a code file that
// says no block is the sandbox missing (port.ErrUnavailable) and the step
// not ready, with the child's line as the hint, and the tool never ran.
// Risk: a machine whose kernel has no block read as a tool that failed, or
// as a cell that ran.
func TestAHeldStepTheBlockCouldNotHoldIsTheSandboxMissing(t *testing.T) {
	t.Parallel()
	r, tl, s, mark := heldStep(t, "")
	setMode(t, s.Scratch.Dir, "no block")
	_, err := stepRunOf(t, r)
	if !errors.Is(err, port.ErrUnavailable) || !errors.Is(err, port.ErrStepNotReady) || !strings.Contains(fmt.Sprint(err), "no Landlock") {
		t.Errorf("no block = %v; want unavailable and not ready, with the child's line", err)
	}
	if fileThere(mark) {
		t.Error("the tool ran")
	}
	if got := lastHeld(t, tl); got != tool.HeldNoBlock {
		t.Errorf("Ran.Held = %q, want %q", got, tool.HeldNoBlock)
	}
}

// TestEveryOtherAnswerOfTheHeldChildIsNotRun: a code file that holds not
// started, nothing, more than one byte or a byte of no answer is a refusal,
// never the sandbox missing and never a run, whatever the child prints and
// whatever code it ends on. Risk: an answer forged or garbled toward armed,
// or a child's words read as the answer.
func TestEveryOtherAnswerOfTheHeldChildIsNotRun(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"not started", "empty", "extra", "unknown", "lies"} {
		r, tl, s, mark := heldStep(t, "")
		setMode(t, s.Scratch.Dir, mode)
		res, err := stepRunOf(t, r)
		if !errors.Is(err, port.ErrRefused) || errors.Is(err, port.ErrUnavailable) {
			t.Errorf("%s: %+v, %v; want refused, and not unavailable", mode, res, err)
		}
		if fileThere(mark) {
			t.Errorf("%s: the tool ran", mode)
		}
		if got := lastHeld(t, tl); got != tool.HeldNotStarted {
			t.Errorf("%s: Ran.Held = %q, want %q", mode, got, tool.HeldNotStarted)
		}
	}
}

// TestAHeldStepIsHeldToItsFoldersAndNothingAbove: the child is given the
// scratch folder and the Home read-write and the program's folder read-only,
// never the project root nor a root of the system, each once, and a code
// file in a temporary folder of its own beneath none of them. Risk: a tool
// behind the block that can write the project or reach its own answer.
func TestAHeldStepIsHeldToItsFoldersAndNothingAbove(t *testing.T) {
	t.Parallel()
	home := private(t)
	r, tl, s, _ := heldStep(t, home)
	if _, err := stepRunOf(t, r); err != nil {
		t.Fatalf("an armed held run = %v", err)
	}
	b, err := os.ReadFile(filepath.Join(filepath.FromSlash(s.Scratch.Dir), fakeHeld))
	if err != nil {
		t.Fatal(err)
	}
	var h exit.Held
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	scratch, root := filepath.FromSlash(s.Scratch.Dir), filepath.FromSlash(string(s.Root))
	if len(h.ReadWrite) == 0 || h.ReadWrite[0] != scratch || !slices.Contains(h.ReadWrite, filepath.FromSlash(home)) {
		t.Errorf("read-write = %q, want the scratch folder %s first and the Home %s", h.ReadWrite, scratch, home)
	}
	prog := tl.Ran()[len(tl.Ran())-1].Argv[0]
	real, err := filepath.EvalSymlinks(filepath.FromSlash(prog))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(h.ReadOnly, filepath.Dir(real)) {
		t.Errorf("read-only = %q, want the program's folder %s", h.ReadOnly, filepath.Dir(real))
	}
	all := slices.Concat(h.ReadWrite, h.ReadOnly)
	for i, d := range all {
		if d == root || filepath.Dir(d) == d || slices.Contains(all[i+1:], d) {
			t.Errorf("the folder %s is granted: the project root, a root of the system, or named twice (%q)", d, all)
		}
		if beneath(d, h.Temp) {
			t.Errorf("the code file's folder %s is the granted %s or beneath it", h.Temp, d)
		}
	}
	if filepath.Dir(h.Code) != h.Temp {
		t.Errorf("the code file %s is not in the run's own folder %s", h.Code, h.Temp)
	}
	if _, err := os.Lstat(h.Temp); err == nil {
		t.Errorf("the run's own folder %s is left after the run", h.Temp)
	}
}

// TestAHeldRunWhoseTemporaryFolderIsGrantedIsNotRun: a held run whose own
// folder would be beneath a grant, where the tool could reach its answer,
// is refused, not the sandbox missing, and nothing is started: both when
// no fresh folder apart from the grants is given (hosttrust.FreshFolder's
// answer for a temporary folder inside one) and when one is made inside
// the scratch folder anyway (the apart check after it). Risk: a tool that
// writes armed itself, or a cell read as "sandbox missing" for what a
// setting caused.
func TestAHeldRunWhoseTemporaryFolderIsGrantedIsNotRun(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		fresh func(scratch string) func(apart []string, prefix string) (string, func() error, error)
	}{
		{"none given apart from the grants", func(string) func([]string, string) (string, func() error, error) {
			return func([]string, string) (string, func() error, error) {
				return "", nil, errors.New("the account's temporary folder is inside a folder the step is granted")
			}
		}},
		{"made inside the scratch folder", func(scratch string) func([]string, string) (string, func() error, error) {
			return func(_ []string, prefix string) (string, func() error, error) {
				dir := filepath.Join(scratch, prefix+"inside")
				return dir, func() error { return os.Remove(dir) }, os.Mkdir(dir, 0o700)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r, tl, s, mark := heldStep(t, private(t))
			tool.FreshIn(tl, c.fresh(filepath.FromSlash(s.Scratch.Dir)))
			before := len(tl.Ran())
			_, err := stepRunOf(t, r)
			if !errors.Is(err, port.ErrRefused) || errors.Is(err, port.ErrUnavailable) {
				t.Errorf("a granted temporary folder = %v; want refused, and not unavailable", err)
			}
			if fileThere(mark) || len(tl.Ran()) != before {
				t.Errorf("something started: the mark there %v, runs %d after %d", fileThere(mark), len(tl.Ran()), before)
			}
		})
	}
}

// TestAHeldRunWithNoAbsoluteSelfIsNotRun: a build given no absolute path to
// its own binary starts nothing at the sandboxed level. Risk: a held child
// found by name on the PATH.
func TestAHeldRunWithNoAbsoluteSelfIsNotRun(t *testing.T) {
	t.Parallel()
	for _, self := range []string{"", "gragas", "./gragas"} {
		root, mark := private(t), private(t)+"/ran"
		prog := program(t, private(t)+"/lint-a", answering(configtest.LogArgs(mark)))
		tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
			VersionWait: versionWait, Self: self})
		s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
			Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
		if _, err := stepRunOf(t, bind(t, tl, s)); !errors.Is(err, port.ErrRefused) || fileThere(mark) {
			t.Errorf("Self %q: %v, the tool ran %v; want refused and nothing run", self, err, fileThere(mark))
		}
	}
}

// TestTheStartCheckPassesOnlyOnItsNonceBehindTheBlock: the start check
// passes when gragas's own binary, run behind the block, answers its nonce,
// and is the sandbox missing when the block could not be set or no binary
// was given. Risk: a level answered sandboxed on a machine where nothing has
// ever started behind the block.
func TestTheStartCheckPassesOnlyOnItsNonceBehindTheBlock(t *testing.T) {
	t.Parallel()
	tl := tool.New(tool.Config{Path: pathFolder(), Lang: "C", Self: self(t)})
	dir := private(t)
	if err := tl.StartCheck(t.Context(), filepath.FromSlash(dir)); err != nil {
		t.Errorf("the start check = %v, want it passed", err)
	}
	setMode(t, dir, "no block")
	if err := tl.StartCheck(t.Context(), filepath.FromSlash(dir)); !errors.Is(err, port.ErrUnavailable) {
		t.Errorf("the start check with no block = %v, want unavailable", err)
	}
	setMode(t, dir, "lies")
	if err := tl.StartCheck(t.Context(), filepath.FromSlash(dir)); !errors.Is(err, port.ErrUnavailable) {
		t.Errorf("the start check of a child that lies = %v, want unavailable", err)
	}
	none := tool.New(tool.Config{Path: pathFolder(), Lang: "C"})
	if err := none.StartCheck(t.Context(), filepath.FromSlash(private(t))); !errors.Is(err, port.ErrUnavailable) {
		t.Errorf("the start check with no Self = %v, want unavailable", err)
	}
}

// fileThere is whether a file is at p.
func fileThere(p string) bool {
	_, err := os.Lstat(filepath.FromSlash(p))
	return err == nil
}
