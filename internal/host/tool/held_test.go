package tool_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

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
// and runs the tool, as the exec does, with fakeBlocked set in its
// environment, the fake block; so do the probe's modes; every other mode
// writes what it names and runs nothing. It keeps the argv it was given
// beside the mode file, so a test reads the folders the step was held to.
// With exit.ProbeWord it is the start check's program (fakeProbe).
const (
	fakeMode    = "fake-mode"
	fakeHeld    = "fake-held.json"
	fakeBlocked = "GRAGAS_FAKE_BLOCKED"
)

// probeModes are the fake probe's modes, each a way the start check must not pass but for
// the first: "armed" reaches both with no block and is denied both behind
// the fake one; "probe dials" dials the listener behind it and says denied;
// "probe reads" reads the file behind it; "host refuses" is a control that
// tries nothing and says failed and denied; "no nonce" answers another
// nonce in both runs.
func probeModes() []string { return []string{"probe dials", "probe reads", "host refuses", "no nonce"} }

// fakeAnswer is the code file content the fake child leaves in mode, and
// whether the mode is one it knows.
func fakeAnswer(mode string) (string, bool) {
	switch mode {
	case "armed", "probe dials", "probe reads", "host refuses", "no nonce", "leaves":
		return string(exit.HeldArmed), true
	case "no block":
		return string(exit.HeldNoBlock), true
	case "not started", "lies", "not started, leaves", "not started, over its cap":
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
		return fakeProbe(os.Args[2:]), true
	case exit.HeldWord:
		return fakeChild(os.Args[2:]), true
	case leaveWord:
		return leave(), true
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
	if strings.HasSuffix(mode, "leaves") && leave() != exit.Done {
		return exit.Failed
	}
	switch {
	case answer == string(exit.HeldArmed):
		// The exec, as near as a test comes without the block: the tool with
		// the argv's words, this process's environment with the fake block
		// marked, and its stdio. It hands on all that gragas gave it, else no
		// test could see a variable too many.
		res, err := proc.Run(context.Background(), proc.Cmd{Path: h.Path, Args: h.Args, Env: append(os.Environ(), fakeBlocked+"=1"),
			Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Timeout: time.Minute, MaxOutput: 1 << 20, Drain: 10 * time.Second})
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake held child:", err)
			return exit.Failed
		}
		return res.Code
	case mode == "no block":
		fmt.Fprintln(os.Stderr, "gragas held-run: landlock: this kernel has no Landlock")
	case mode == "not started, over its cap":
		fmt.Print(strings.Repeat("x", plugin.MaxStream+1))
	case mode == "lies":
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

// fakeProbe is the start check's program, as host/sandbox's Probe answers,
// with the mode file in the folder it runs in deciding how it lies:
// behind the fake block (fakeBlocked) it says denied of both and tries
// neither, and with no block it tries both, but as probeModes says.
func fakeProbe(args []string) int {
	if len(args) != 3 {
		return exit.Usage
	}
	nonce, addr, file := args[0], args[1], args[2]
	mode := "armed"
	if b, err := os.ReadFile(fakeMode); err == nil {
		mode = strings.TrimSpace(string(b))
	}
	if mode == "no nonce" {
		nonce = strings.Repeat("0", len(nonce))
	}
	if mode == "leaves" && os.Getenv(fakeBlocked) == "" && leave() != exit.Done {
		return exit.Failed
	}
	dial, read := exit.ProbeDenied, exit.ProbeDenied
	switch blocked := os.Getenv(fakeBlocked) != ""; {
	case !blocked && mode == "host refuses":
		dial = exit.ProbeFailed
	case !blocked:
		dial, read = tried(fakeDial(addr)), tried(fakeRead(file))
	case mode == "probe dials":
		if fakeDial(addr) != nil {
			dial = exit.ProbeFailed
		}
	case mode == "probe reads":
		read = tried(fakeRead(file))
	}
	fmt.Println(exit.ProbeLine(nonce, dial, read))
	return exit.Done
}

func fakeDial(addr string) error {
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return err
	}
	return c.Close()
}

func fakeRead(file string) error {
	_, err := os.ReadFile(file)
	return err
}

// tried is reached for no error, failed for any.
func tried(err error) string {
	if err != nil {
		return exit.ProbeFailed
	}
	return exit.ProbeReached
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
func heldStep(t *testing.T, home string, linked ...string) (port.StepRunner, *tool.Tool, plugin.Scope, string) {
	t.Helper()
	root, mark := private(t), private(t)+"/ran"
	prog := program(t, private(t)+"/lint-a", answering(fake.AppendArgs(mark), fake.Out("tool ran\n")))
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t), Home: home})
	s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
		Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
	s.Scratch.Linked = filepath.ToSlash(strings.Join(linked, ""))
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

// TestAHeldStepsCacheThroughALinkIsGivenByItsRealPath: with the tools cache
// reached through a link of this account's own, as a linked ~/.cache is, each
// kept folder is granted read-write by the path with no link in it, and the
// step's variables name those same paths, each once. go-proc's block takes a
// read-write folder by its real path alone, and a program told another name
// than the granted one could be refused its own cache.
// Risk: a sandboxed step that is not run where the cache folder is a link, or
// one whose cache variable names a folder its block does not know.
// Planted: the path as it is written in cacheFolders (red).
func TestAHeldStepsCacheThroughALinkIsGivenByItsRealPath(t *testing.T) {
	t.Parallel()
	real, link := private(t), private(t)+"/link"
	testenv.Link(t, filepath.FromSlash(real), filepath.FromSlash(link))
	root, home := private(t), private(t)
	prog := program(t, private(t)+"/lint-a", answering(fake.PrintEnv(cacheNames()...)))
	tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
		VersionWait: versionWait, Self: self(t), Home: home, Cache: link + "/tools"})
	s := cached(t, root, "1.0.0")
	s.Floor, s.Scratch = plugin.LevelSandboxed, model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}
	vars := cacheVars(t, tl, s)
	h := heldAs(t, s.Scratch.Dir)
	tools := filepath.Join(filepath.FromSlash(real), "tools")
	want := []string{filepath.FromSlash(s.Scratch.Dir), filepath.FromSlash(home)}
	for i, name := range cacheNames() {
		if len(vars) != len(cacheNames()) || !beneath(tools, vars[i]) || filepath.Base(vars[i]) != name {
			t.Fatalf("the cache variables = %q, want a folder below %s for each of %v", vars, tools, cacheNames())
		}
		want = append(want, vars[i])
	}
	if len(h.ReadWrite) != len(want)+1 || !slices.Equal(h.ReadWrite[:len(want)], want) || !beneath(tools, h.ReadWrite[len(want)]) {
		t.Errorf("read-write = %q, want exactly %q and the Home's cache below %s", h.ReadWrite, want, tools)
	}
}

// heldAs is the argv the fake child of the run in dir was given.
func heldAs(t *testing.T, dir string) exit.Held {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(filepath.FromSlash(dir), fakeHeld))
	if err != nil {
		t.Fatal(err)
	}
	var h exit.Held
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	return h
}

// TestAHeldStepReadsTheLinkedFolderAndCannotWriteIt: the folder linked into
// the scratch folder, a project's installed packages, is granted read-only
// and never read-write. Risk: a tool behind the block that changes the
// packages a project runs. With folders linked at two levels, each is granted
// by name and no folder around them.
// Planted: the first alone (red: the upper one is not read-only).
func TestAHeldStepReadsTheLinkedFolderAndCannotWriteIt(t *testing.T) {
	t.Parallel()
	deps, above := private(t), private(t)
	_, tl, s, _ := heldStep(t, private(t), deps)
	s.Scratch.LinkedAbove = []string{filepath.ToSlash(above)}
	if _, err := stepRunOf(t, bind(t, tl, s)); err != nil {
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
	linked := filepath.FromSlash(deps) // the held child is given its folders in the system's form
	if !slices.Contains(h.ReadOnly, linked) || slices.Contains(h.ReadWrite, linked) {
		t.Errorf("read-only = %q, read-write = %q; want the linked folder %s read-only alone", h.ReadOnly, h.ReadWrite, linked)
	}
	up := filepath.FromSlash(above)
	if !slices.Contains(h.ReadOnly, up) || slices.Contains(h.ReadWrite, up) || slices.Contains(h.ReadOnly, filepath.Dir(up)) {
		t.Errorf("read-only = %q, read-write = %q; want the folder above %s read-only and nothing around it", h.ReadOnly, h.ReadWrite, up)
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
		prog := program(t, private(t)+"/lint-a", answering(fake.AppendArgs(mark)))
		tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
			VersionWait: versionWait, Self: self})
		s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
			Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
		if _, err := stepRunOf(t, bind(t, tl, s)); !errors.Is(err, port.ErrRefused) || fileThere(mark) {
			t.Errorf("Self %q: %v, the tool ran %v; want refused and nothing run", self, err, fileThere(mark))
		}
	}
}

// TestAHeldStepWhoseProgramFolderHoldsTheRootOrTheHomeIsNotRun: a program
// whose folder holds the project root, is the account's home, or holds the
// home is refused at the sandboxed level, naming the folder, and the tool
// never runs: its folder would be granted read-only. Risk: a step behind
// the block that reads the whole project or every file of the account
// through its program's folder.
func TestAHeldStepWhoseProgramFolderHoldsTheRootOrTheHomeIsNotRun(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		claim      string
		root, home func(folder string) string
	}{
		{"holds the project root", func(f string) string { return f + "/proj" }, func(string) string { return private(t) }},
		{"is the home", func(string) string { return private(t) }, func(f string) string { return f }},
		{"holds the home", func(string) string { return private(t) }, func(f string) string { return f + "/me" }},
	} {
		folder, mark := private(t), private(t)+"/ran"
		root, home := row.root(folder), row.home(folder)
		for _, d := range []string{root, home} {
			if err := os.MkdirAll(filepath.FromSlash(d), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		prog := program(t, folder+"/lint-a", answering(fake.AppendArgs(mark)))
		tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
			VersionWait: versionWait, Self: self(t), AccountHome: filepath.FromSlash(home)})
		s := plugin.Scope{Manifest: stepManifest(), Root: model.Root(root), Floor: plugin.LevelSandboxed, Note: (&notes{}).note,
			Scratch: model.Scratch{Dir: private(t), Level: model.Sandboxed, Seconds: 60}}
		_, err := stepRunOf(t, bind(t, tl, s))
		if !errors.Is(err, port.ErrRefused) || !strings.Contains(fmt.Sprint(err), "granted read-only") || fileThere(mark) {
			t.Errorf("a program whose folder %s: %v, the tool ran %v; want refused naming the read-only grant, nothing run", row.claim, err, fileThere(mark))
		}
	}
}

// TestAProgramFolderIsNotTheRootOfItsVolumeAndResolves: a program in the root
// of its volume, and one whose path leads to no place, give a held run no
// folder to read and are refused with the reason; one in a folder of its own
// gives that folder. No project and no home is named, so neither refuses for
// another reason, as where they are on another volume than the program.
// Risk: a step behind the block that reads a whole volume.
func TestAProgramFolderIsNotTheRootOfItsVolumeAndResolves(t *testing.T) {
	t.Parallel()
	tl := tool.New(tool.Config{})
	folder := private(t)
	prog := program(t, folder+"/lint-a", answering())
	if got, err := tool.ProgramFoldersOf(tl, "", prog); err != nil || !slices.Equal(got, []string{realDir(t, filepath.FromSlash(folder))}) {
		t.Errorf("a program in a folder of its own: %q, %v; want that folder", got, err)
	}
	plain := folder + "/plain"
	if err := os.WriteFile(filepath.FromSlash(plain), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	top := filepath.FromSlash(folder)
	for filepath.Dir(top) != top {
		top = filepath.Dir(top)
	}
	for _, row := range []struct{ claim, path, says string }{
		{"in the root of its volume", filepath.Join(top, "gragas-test-no-such-program"), "is the root of its volume"},
		{"below a plain file", plain + "/lint-a", "could not be resolved"},
	} {
		got, err := tool.ProgramFoldersOf(tl, "", row.path)
		if !errors.Is(err, port.ErrRefused) || !strings.Contains(fmt.Sprint(err), row.says) || len(got) != 0 {
			t.Errorf("a program %s: %q, %v; want refused, saying %q", row.claim, got, err, row.says)
		}
	}
}

// TestTheStartCheckPassesOnlyOnAControlReachedAndABlockDenied: the start
// check passes when the probe with no block reaches the listener and the
// file and the probe behind the block is denied both, the listener taking
// nothing; a held child with no block or one that lies, a probe that dials
// or reads behind the block, a control the host refuses, and an answer of
// another nonce are each unavailable, as is no Self. Risk: a cell recorded
// as sandboxed behind a block that let the network or a file through, or
// on a host whose own refusals read as the block's.
func TestTheStartCheckPassesOnlyOnAControlReachedAndABlockDenied(t *testing.T) {
	t.Parallel()
	tl := tool.New(tool.Config{Path: pathFolder(), Lang: "C", Self: self(t)})
	dir := private(t)
	if err := tl.StartCheck(t.Context(), filepath.FromSlash(dir)); err != nil {
		t.Errorf("the start check = %v, want it passed", err)
	}
	for _, mode := range append([]string{"no block", "lies"}, probeModes()...) {
		setMode(t, dir, mode)
		if err := tl.StartCheck(t.Context(), filepath.FromSlash(dir)); !errors.Is(err, port.ErrUnavailable) {
			t.Errorf("the start check, %s = %v, want unavailable", mode, err)
		}
	}
	setMode(t, dir, "host refuses")
	if err := tl.StartCheck(t.Context(), filepath.FromSlash(dir)); err == nil || !strings.Contains(err.Error(), "the control") {
		t.Errorf("the start check of a host that refuses = %v, want it named as the control's", err)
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

// TestTheReadOnlyListIsExactlyTheProgramAndTheLinks: nothing else is granted
// beside the linked folders, the project's root least of all.
// Planted: the root granted beside the links (red).
func TestTheReadOnlyListIsExactlyTheProgramAndTheLinks(t *testing.T) {
	t.Parallel()
	deps, above := private(t), private(t)
	_, tl, s, _ := heldStep(t, private(t), deps)
	s.Scratch.LinkedAbove = []string{filepath.ToSlash(above)}
	if _, err := stepRunOf(t, bind(t, tl, s)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(filepath.FromSlash(s.Scratch.Dir), fakeHeld))
	if err != nil {
		t.Fatal(err)
	}
	var h exit.Held
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(filepath.FromSlash(tl.Ran()[len(tl.Ran())-1].Argv[0]))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Dir(real), filepath.FromSlash(deps), filepath.FromSlash(above)}
	if !slices.Equal(h.ReadOnly, want) {
		t.Errorf("read-only = %q, want exactly %q", h.ReadOnly, want)
	}
}

// TestAHeldStepInAFolderOfTheMadeOneWritesThatFolderAlone: a step bound to a
// config two folders down starts there and writes there alone. The made folder
// is read-only, so a link at its top lies beneath a grant.
// Planted: the made folder granted read-write (red).
func TestAHeldStepInAFolderOfTheMadeOneWritesThatFolderAlone(t *testing.T) {
	t.Parallel()
	deps, above, home := private(t), private(t), private(t)
	_, tl, s, _ := heldStep(t, home, deps)
	s.Scratch.LinkedAbove = []string{filepath.ToSlash(above)}
	s.Scratch.Made = s.Scratch.Dir
	s.Scratch.Dir += "/pkg/sub"
	if err := os.MkdirAll(filepath.FromSlash(s.Scratch.Dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := stepRunOf(t, bind(t, tl, s)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(filepath.FromSlash(s.Scratch.Dir), fakeHeld))
	if err != nil {
		t.Fatal(err)
	}
	var h exit.Held
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(filepath.FromSlash(tl.Ran()[len(tl.Ran())-1].Argv[0]))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.FromSlash(s.Scratch.Dir), filepath.FromSlash(home)}; !slices.Equal(h.ReadWrite, want) {
		t.Errorf("read-write = %q, want exactly %q", h.ReadWrite, want)
	}
	if want := []string{filepath.Dir(real), filepath.FromSlash(s.Scratch.Made), filepath.FromSlash(deps), filepath.FromSlash(above)}; !slices.Equal(h.ReadOnly, want) {
		t.Errorf("read-only = %q, want exactly %q", h.ReadOnly, want)
	}
}

// TestARunFolderOutsideTheMadeOneIsRefused: the folder a step runs in lies in
// the folder it is granted, so a scratch folder that says another is not bound.
// Planted: bound all the same (red).
func TestARunFolderOutsideTheMadeOneIsRefused(t *testing.T) {
	t.Parallel()
	_, tl, s, _ := heldStep(t, private(t), private(t))
	for _, made := range []string{filepath.ToSlash(private(t)), s.Scratch.Dir, s.Scratch.Dir + "-", s.Scratch.Dir + "/.."} {
		s.Scratch.Made = made
		if _, err := tl.Bind(t.Context(), s); err == nil || !strings.Contains(err.Error(), "does not lie in") {
			t.Errorf("bound with the made folder %s: %v", made, err)
		}
	}
}
