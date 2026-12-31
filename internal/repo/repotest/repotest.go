// Package repotest holds the helpers the repository's tests share across internal and
// internal/repo/<group>: the pinned tools, the Taskfile run from the clone, and the reads of
// tools.yaml and the lint config. Each helper takes the module's root, as the test's own
// package names it, since a test runs in its own package's folder. It imports no stand-in, so each helper that runs a
// program takes the environment the tests were started with, configtest.Inherited, from its
// caller. A test imports it from _test.go files only.
package repotest

import (
	"bytes"
	"debug/buildinfo"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/digest"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// ToolPin is a tool's pin in tools.yaml, doc: the line its version run
// says and the sha256 of its program on each platform tools.yaml names. It
// fails on a file that pins no such tool, pins it twice, has no line, or
// has a platform with no sum or none at all, so a missing pin never reads as
// any binary. The test holds the program to every platform's sum, not this
// one's: arch.ports.1 keeps the platform out of a test, and a program pinned
// for another platform does not run here, so its version run fails.
func ToolPin(doc *ordered.Map, id string) (says string, sums []string, err error) {
	found := 0
	built := false
	for _, v := range doc.List("tools") {
		tool, ok := v.(*ordered.Map)
		if !ok || tool.Str("id") != id {
			continue
		}
		found++
		says = tool.Str("says")
		built = tool.Str("from") == "go"
		p := tool.Sub("platforms")
		if p == nil {
			continue
		}
		for _, name := range p.Keys() {
			sum := ""
			if pin := p.Sub(name); pin != nil {
				sum = pin.Str("sha256")
			}
			if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(sum) {
				return "", nil, fmt.Errorf("tools.yaml pins no sha256 of %s for %s", id, name)
			}
			sums = append(sums, sum)
		}
	}
	switch {
	case found != 1:
		return "", nil, fmt.Errorf("tools.yaml pins %s %d times, want once", id, found)
	case says == "":
		return "", nil, fmt.Errorf("tools.yaml's %s says nothing its version run must print", id)
	case len(sums) == 0 && !built:
		return "", nil, fmt.Errorf("tools.yaml pins %s on no platform", id)
	}
	return says, sums, nil
}

// BuiltPinned holds the program at bin, a go tool built from the tools module,
// the way task tools-check holds it (builtFromTheLock of cmd/gragas-dev): its
// build info (go version -m) names the main module and every dependency that has
// a sum, each as a line of the tool's own sum file in tools, so a program built before a pin moved,
// or against other dependencies than the lock's, is refused. A source build
// carries no release sha, so none is read: a sha256 pins a
// downloaded release program, and this holds a program the hook builds itself.
func BuiltPinned(root, bin string) error {
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return fmt.Errorf("%s has no build info: %w; task tools builds it", bin, err)
	}
	// A tool's module is a folder of tools named for it, or a mod and a sum file
	// there named for it; hatch's is tools itself, which the hooks run it from.
	// the program is named for its tool, with the extension its system gives it
	id := strings.TrimSuffix(filepath.Base(bin), filepath.Ext(bin))
	name := id + "/go.sum"
	if id == "hatch" {
		name = "go.sum"
	} else if _, err := os.Stat(filepath.Join(root, "tools", id+".sum")); err == nil {
		name = id + ".sum"
	}
	sums, err := os.ReadFile(filepath.Join(root, "tools", filepath.FromSlash(name)))
	if err != nil {
		return err
	}
	lines := map[string]bool{}
	for line := range strings.SplitSeq(string(sums), "\n") {
		lines[line] = true
	}
	held := func(m *debug.Module) error {
		if m.Sum == "" {
			return fmt.Errorf("%s: module %s has no sum in its build info; task tools builds it", bin, m.Path)
		}
		if !lines[m.Path+" "+m.Version+" "+m.Sum] {
			return fmt.Errorf("%s: %s %s %s is no line of tools/%s; task tools builds the pinned one", bin, m.Path, m.Version, m.Sum, name)
		}
		return nil
	}
	if err := held(&info.Main); err != nil {
		return err
	}
	for _, d := range info.Deps {
		if d.Replace != nil {
			if err := held(d.Replace); err != nil {
				return err
			}
			continue
		}
		if d.Sum == "" {
			continue // as the shell reads a dep line that has none
		}
		if err := held(d); err != nil {
			return err
		}
	}
	return nil
}

// SumPinned holds the program at bin to the sums tools.yaml pins: it is refused,
// naming bin, when its sha256 is on no platform's line. A wrapper that runs the
// real binary says what the real one says, so only this check refuses it.
func SumPinned(bin string, sums []string) error {
	prog, err := os.ReadFile(bin)
	if err != nil {
		return fmt.Errorf("%w; task tools places it", err)
	}
	if got := digest.Hex(prog); !slices.Contains(sums, got) {
		return fmt.Errorf("%s has sha256 %s, which tools.yaml pins on no platform; task tools places the pinned one", bin, got)
	}
	return nil
}

// RunTaskFrom runs the task name with the pinned task, in inherited (the environment the tests
// were started with) and the pinned tools first on PATH; with the Taskfile at taskfile, when it is not empty:
// a copy of the repository's own in a copied root, whose tasks run in the
// copy's folder. The pinned tools stay the repository's, and the variables that
// read the repository's files with sh are given on the command line, so the
// copy needs only the files its task reads.
func RunTaskFrom(t *testing.T, root string, inherited []string, taskfile, name string, settings ...string) (string, bool) {
	t.Helper()
	if _, err := os.Stat(PinnedPath(t, root, inherited, "node")); err != nil {
		t.Fatal("the pinned node is not installed: run task tools")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(abs, ".tools", "bin")
	var gateDir []string // the copy has no ./cmd/gragas-dev for GATE's go run, so the gate is the repository's, by the environment
	var args []string
	if taskfile != "" {
		// TOOLS is read by sh in a member's command, where a backslash is an
		// escape; the real Taskfile's default is slash-separated, so this
		// override is too. ToSlash is identity on Unix.
		args = append(args, "--taskfile", taskfile, "TOOLS="+filepath.ToSlash(bin), "SMOKE_RUN=^$", `GATE=go run -C "$GATE_DIR" -trimpath ./cmd/gragas-dev`)
		gateDir = append(gateDir, "GATE_DIR="+abs)
	}
	args = append(args, name)
	args = append(args, settings...)
	env := append(append(slices.Clone(inherited), gateDir...), "PATH="+bin+string(os.PathListSeparator)+InheritedPath(inherited))
	out, code := combined(t, proc.Cmd{Path: PinnedTask(t, root, inherited), Args: args, Dir: abs, Env: env, Timeout: runTimeout, Drain: proc.DefaultDrain})
	// A member's tool (a formatter, node) prints a file with the host's
	// separator, a backslash on Windows; the checks name a file with forward
	// slashes, so a member's output is read in that one form on every system.
	// ToSlash is identity on Unix.
	return filepath.ToSlash(out), code == 0
}

// runTimeout is how long a task or a build of these helpers may run: the Taskfile's TEST_TIMEOUT,
// which the go test that calls them is held to as well.
const runTimeout = 20 * time.Minute

// runOutput is the most of each stream of a program these helpers run that is kept.
const runOutput = 64 << 20

// combined runs c through proc.Run and answers what it printed, both streams in the order read,
// and its exit code. A run that did not reach its end, at its timeout or past runOutput among
// them, fails the test: a test that expects a task to be refused must not pass on one.
func combined(t *testing.T, c proc.Cmd) (string, int) {
	t.Helper()
	var out bytes.Buffer
	c.Stdout, c.Stderr, c.MaxOutput = &out, &out, runOutput
	res, err := proc.Run(t.Context(), c)
	if err != nil {
		t.Fatalf("%s: %v\n%s", c.Path, err, out.String())
	}
	return out.String(), res.Code
}

// goPath is the go on this process's PATH.
func goPath(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// List is every entry below from, a slash path from the root ("" is the root): files,
// folders, links and special files, as host/fs's Tree, the walk's owner
// (gate/shared.json), lists them, none left out. An error ends the test, and so
// does a folder that is empty or not there.
func List(t *testing.T, root, from string) []model.Entry {
	t.Helper()
	tree, _, entries := list(t, root, from)
	shut(t, tree)
	return entries
}

// shut closes a tree, so no folder it opened is held past the read.
func shut(t *testing.T, tree *hostfs.Tree) {
	t.Helper()
	if err := tree.Close(); err != nil {
		t.Error(err)
	}
}

// ListOrNone is List for a caller to which an empty or missing folder is an
// answer: the entries below from, or none.
func ListOrNone(t *testing.T, root, from string) []model.Entry {
	t.Helper()
	tree, _, entries := open(t, root, from)
	shut(t, tree)
	return entries
}

// list is List with the open tree it read, which its caller closes.
func list(t *testing.T, root, from string) (*hostfs.Tree, model.Root, []model.Entry) {
	t.Helper()
	tree, r, entries := open(t, root, from)
	if len(entries) == 0 {
		t.Fatalf("%s: nothing below it", from)
	}
	return tree, r, entries
}

// open lists from on a tree its caller closes.
func open(t *testing.T, root, from string) (*hostfs.Tree, model.Root, []model.Entry) {
	t.Helper()
	tree := &hostfs.Tree{}
	r, err := tree.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := tree.List(r, from, model.Every)
	if err != nil {
		t.Fatal(err)
	}
	return tree, r, entries
}

// CopyTree copies the files under from, by path from the root, into the same
// paths under to. It refuses a link or other special file, which none of the
// copied trees holds.
func CopyTree(t *testing.T, root, from, to string) {
	t.Helper()
	tree, r, entries := list(t, root, from)
	defer shut(t, tree)
	for _, e := range entries {
		switch {
		case e.Dir:
			continue
		case e.Special:
			t.Fatalf("%s: not a regular file, so not copied", e.Path)
		}
		b, err := tree.Read(r, e.Path)
		if err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(to, filepath.FromSlash(e.Path))
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// InheritedPath is the PATH the tests were started with, read from inherited, that environment.
func InheritedPath(inherited []string) string {
	for _, kv := range inherited {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			return v
		}
	}
	return ""
}

// AppendTo adds text to a file of dir, which it makes if it is not there.
func AppendTo(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(old, text...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// VarLine is the value of the Taskfile's top-level var name, or "".
func VarLine(task, name string) string {
	m := regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(name) + `: (.*)$`).FindStringSubmatch(task)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// GateBinary is gragas-dev built from the repository at abs into a folder of
// the test's own, so a Taskfile copied to a scratch folder runs the built gate
// (its GATE var is a go run of ./cmd/gragas-dev, which the scratch folder has
// no source for).
func GateBinary(t *testing.T, abs string, inherited []string) string {
	t.Helper()
	// GATE runs this binary through sh, where a backslash is an escape and a
	// program is found only under its .exe on Windows; the path is
	// built with that suffix and handed back slash-separated. GoEXE and ToSlash
	// are identity on Unix.
	out := filepath.Join(testenv.TempDir(t), "gragas-dev"+GoEXE(t, inherited))
	msg, code := combined(t, proc.Cmd{Path: goPath(t), Args: []string{"build", "-trimpath", "-o", out, "./cmd/gragas-dev"}, Dir: abs, Env: inherited, Timeout: runTimeout, Drain: proc.DefaultDrain})
	if code != 0 {
		t.Fatalf("go build gragas-dev: exit status %d\n%s", code, msg)
	}
	return filepath.ToSlash(out)
}

// ToolchainPin is GOTOOLCHAIN set to the toolchain go.mod asks for (ModToolchain), for a child that
// runs the pinned task: the isolation gives every child GOTOOLCHAIN=local, and the Taskfile's guard
// refuses anything but that toolchain, so a test that means to get past the guard names it.
func ToolchainPin(t *testing.T, root string) string {
	t.Helper()
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	tc, ok := ModToolchain(string(mod))
	if !ok {
		t.Fatal("go.mod has neither a toolchain line nor a go line")
	}
	return "GOTOOLCHAIN=" + tc
}

// ModToolchain is the toolchain a go.mod's text asks for, by Go's own rule:
// the toolchain line, or else go and the go line's version, since go mod tidy
// drops a toolchain line that names the go line's own release. A go.mod with
// neither asks for none.
func ModToolchain(mod string) (string, bool) {
	var goLine string
	for line := range strings.Lines(mod) {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		switch f[0] {
		case "toolchain":
			return f[1], true
		case "go":
			goLine = "go" + f[1]
		}
	}
	return goLine, goLine != ""
}

// PinnedPath is the clone's own copy of a tool task tools places, by the name go builds it under here:
// a test that opens it by its bare name finds nothing on Windows, where it is <tool>.exe.
func PinnedPath(t *testing.T, root string, inherited []string, name string) string {
	t.Helper()
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(abs, ".tools", "bin", name+GoEXE(t, inherited))
}

// PinnedTask is the clone's own task, by the name go builds it under here.
func PinnedTask(t *testing.T, root string, inherited []string) string {
	t.Helper()
	task := PinnedPath(t, root, inherited, "task")
	if _, err := os.Stat(task); err != nil {
		t.Fatal("the pinned task is not installed: run task tools")
	}
	return task
}

// GoEXE is what go env GOEXE prints on this system: ".exe" on Windows,
// nothing elsewhere.
func GoEXE(t *testing.T, inherited []string) string {
	t.Helper()
	res, err := proc.Run(t.Context(), proc.Cmd{Path: goPath(t), Args: []string{"env", "GOEXE"}, Env: inherited, Timeout: runTimeout, MaxOutput: runOutput, Drain: proc.DefaultDrain})
	if err != nil || res.Code != 0 {
		t.Fatalf("go env GOEXE: exit status %d, %v\n%s", res.Code, err, res.Stderr)
	}
	return strings.TrimSpace(string(res.Stdout))
}

// FakeTool is one program under three names, told apart by the name it runs
// as. As go it answers go env GOEXE with ".exe" and go version -m FILE with
// FILE.info, and does nothing else; as node it prints FAKE_NODE as node
// --version prints on Windows, with a carriage return; as pnpm it does
// nothing. Each call is a file of the folder FAKE_LOG, named by its pid.
const FakeTool = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	args := os.Args[1:]
	call := filepath.Join(os.Getenv("FAKE_LOG"), strconv.Itoa(os.Getpid()))
	_ = os.WriteFile(call, []byte(name+" "+strings.Join(args, " ")+"\n"), 0o600)
	switch {
	case name == "node":
		fmt.Print("v" + os.Getenv("FAKE_NODE") + "\r\n")
	case name == "go" && len(args) == 2 && args[0] == "env" && args[1] == "GOEXE":
		fmt.Println(".exe")
	case name == "go" && len(args) == 3 && args[0] == "version" && args[1] == "-m":
		b, err := os.ReadFile(args[2] + ".info")
		if err != nil {
			os.Exit(1)
		}
		os.Stdout.Write(b)
	}
}
`
