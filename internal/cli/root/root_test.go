package root

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.NoLeaks(configtest.Main(m)))
}

// world is a rulebook in memory, with no generated file, so gen finds
// every one stale, every document valid and no names file. Inputs read:
// testdata/.
func world(t *testing.T) *porttest.Fake {
	t.Helper()
	m := fstest.MapFS{}
	for _, p := range []string{"rulebook/parts.yaml", "rulebook/products.yaml", "rulebook/sources.yaml", "rulebook/baseline.json",
		"rulebook/base/arch/rules/layers.yaml", "rulebook/base/arch/tools.yaml", "rulebook/lang/go/rules/errors.yaml", "presets/layers.yml"} {
		data, err := os.ReadFile(path.Join("testdata", p))
		if err != nil {
			t.Fatal(err)
		}
		m[p] = &fstest.MapFile{Data: data}
	}
	return &porttest.Fake{Repo: m, NamesErr: errors.New("no names file here")}
}

// process is a run of gragas in the world f, with args its arguments: none is
// the bare command, an empty list and never a nil one.
func process(t *testing.T, f *porttest.Fake, args ...string) (Process, *strings.Builder) {
	t.Helper()
	out := &strings.Builder{}
	return Process{
		Args: append([]string{}, args...), Stdout: out, Stamped: "v1.2.3", Commit: "abc1234",
		Config: config.Config{StateDir: t.TempDir()},
		Runs:   f.RunLog(), TOML: f.TOML(),
	}, out
}

func TestTheRunFunctionRunsInProcess(t *testing.T) {
	t.Parallel()
	code, sc, _ := cacheRun(t.Context(), t, world(t), nil)
	said := sc.output()
	if code != exit.Done || !strings.Contains(said, "remove     run old1") {
		t.Fatalf("exit %d, said:\n%s", code, said)
	}
}

// changed is the changes every record of f holds, in order.
func changed(f *porttest.Fake) []string {
	var out []string
	for _, r := range f.Runs {
		out = append(out, r.Changes...)
	}
	return out
}

func TestACancelledRunSaysItWasStoppedAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := world(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	code, sc, _ := cacheRun(ctx, t, f, nil, "--apply")
	said := sc.output()
	if code != exit.Failed || !strings.Contains(said, "stopped by a signal") || !strings.Contains(said, "`gragas cache clear --apply`") {
		t.Fatalf("exit %d, said:\n%s", code, said)
	}
	if got := changed(f); len(got) != 0 {
		t.Errorf("a stopped run changed %v", got)
	}
}

func TestADryRunWritesNothingAndEndsOnTheApplyLine(t *testing.T) {
	t.Parallel()
	f := world(t)
	j, _ := demoteRun(t, func(p *Process) { p.Runs = f.RunLog() })
	code := j.run()
	said := j.sc.output()
	if code != exit.Declined || len(f.Runs) != 0 {
		t.Fatalf("exit %d, runs %d; said:\n%s", code, len(f.Runs), said)
	}
	if rules, _ := j.sc.out.File(j.root, "language/go/rules/errors.yaml"); !strings.Contains(rules, "status: active") {
		t.Errorf("the dry run wrote the rule file:\n%s", rules)
	}
	if !strings.HasSuffix(strings.TrimSpace(said), demoteApply) {
		t.Errorf("the dry run does not end on the apply line:\n%s", said)
	}
}

func TestAFailedWriteNamesTheRun(t *testing.T) {
	t.Parallel()
	code, sc, _ := cacheRun(t.Context(), t, world(t), func(p *Process) {
		p.World.Journal = sweepFails{p.World.Journal}
	}, "--apply")
	said := sc.output()
	if code != exit.Failed || !strings.Contains(said, "disk full") || !strings.Contains(said, "(run ") {
		t.Fatalf("exit %d, said:\n%s", code, said)
	}
}

// sweepFails is a journal whose every sweep fails, as a full disk would.
type sweepFails struct{ port.Journal }

func (sweepFails) Sweep(context.Context, model.Root) (int, error) {
	return 0, errors.New("disk full")
}

func TestARunThatWritesNeedsAStateFolder(t *testing.T) {
	t.Parallel()
	p, _ := process(t, world(t), "cache", "clear", "--apply")
	p.Config.StateDir = ""
	if code, sc := execute(t.Context(), t, p); code != exit.NotReady {
		said := sc.output()
		t.Fatalf("exit %d, want not ready; said:\n%s", code, said)
	}
}

func TestJSONAnswersWithTheResult(t *testing.T) {
	t.Parallel()
	// What a person reads is captured here, where the binary drops it under
	// --json: the acceptance suite holds that stdout is the document alone.
	j, out := demoteRun(t, nil, "--json")
	if code := j.run(); code != exit.Declined {
		t.Fatalf("exit %d, said:\n%s", code, j.told())
	}
	var r coreapi.Result
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatalf("not one JSON document: %v\n%s", err, out)
	}
	if r.Schema != coreapi.ResultSchema || r.Command != "rule demote" || r.Ended != "declined" || r.Apply == nil || *r.Apply || len(r.Changes) == 0 {
		t.Errorf("answer = %+v", r)
	}
}

// TestTheWritingCommandsComeFromTheCode: every command that takes --apply
// carries the writes annotation, and only those (cli.commands.1).
func TestTheWritingCommandsComeFromTheCode(t *testing.T) {
	t.Parallel()
	s := &session{rec: &recorder{}}
	var writing []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		_, marked := c.Annotations[writes]
		takesApply := c.Flags().Lookup("apply") != nil
		if marked != takesApply {
			t.Errorf("%s: writes annotation %v, --apply %v", c.CommandPath(), marked, takesApply)
		}
		if marked {
			writing = append(writing, c.Name())
		}
		for _, k := range c.Commands() {
			walk(k)
		}
	}
	walk(s.newRoot(t.Context()))
	if !slices.Equal(writing, []string{"bind", "clear", "fixture", "new", "supersede", "fetch", "fix", "restart", "import", "init", "recover", "migrate", "add", "approve", "record", "upgrade", "preset", "prove", "rebind", "confirm", "demote", "edit", "exclude", "include", "new", "promote", "renumber", "replace", "restore", "retire", "edit", "new", "remove", "edit", "new", "retire", "unbind", "undo"}) {
		t.Errorf("writing commands = %v, want [bind clear fixture new supersede fetch fix restart import init recover migrate add approve record upgrade preset prove rebind confirm demote edit exclude include new promote renumber replace restore retire edit new remove edit new retire unbind undo]", writing)
	}
}

// TestEveryFlagIsSaid: help is true when every flag has words of its own
// (cli.commands.8); a flag with none would show as a bare name.
func TestEveryFlagIsSaid(t *testing.T) {
	t.Parallel()
	s := &session{rec: &recorder{}}
	n := 0
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			n++
			if strings.TrimSpace(f.Usage) == "" {
				t.Errorf("%s --%s has no help text", c.CommandPath(), f.Name)
			}
		})
		for _, k := range c.Commands() {
			walk(k)
		}
	}
	walk(s.newRoot(t.Context()))
	if n == 0 {
		t.Fatal("no flag was visited")
	}
}

// TestARunThatWritesHoldsTheLockAndKeepsItsRecord: the run lock is taken
// once and dropped through the port, each line of the record is written
// under the log lock, taken and dropped as often, and the record holds every
// write, the way back and the ending (cli.commands.3).
func TestARunThatWritesHoldsTheLockAndKeepsItsRecord(t *testing.T) {
	t.Parallel()
	f := world(t)
	l := &countingLock{}
	code, sc, _ := cacheRun(t.Context(), t, f, func(p *Process) { p.World.Lock = l }, "--apply")
	if code != exit.Done {
		t.Fatalf("exit %d, said:\n%s", code, sc.output())
	}
	if taken, released := l.of(model.RunLock); taken != 1 || released != 1 || len(f.Runs) != 1 {
		t.Fatalf("run lock taken %d, released %d, runs %d; want one of each", taken, released, len(f.Runs))
	}
	r := f.Runs[0]
	// Begin, each change, the way back when there is one, and the close.
	lines := 1 + len(r.Changes) + 1
	if r.Undo != nil {
		lines++
	}
	if taken, released := l.of(model.LogLock); taken != lines || released != lines {
		t.Errorf("log lock taken %d, released %d; want %d of each, one a line of the record", taken, released, lines)
	}
	if r.Code != exit.Done || r.Word != "done" || !slices.Equal(r.Changes, []string{"remove run old1"}) {
		t.Errorf("record = %+v", r)
	}
}

// TestAHeldLockIsBusyAndWritesNothing: another run holds the run lock of
// this root, so this one ends busy, says to run again, and writes nothing.
func TestAHeldLockIsBusyAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := world(t)
	code, sc, _ := cacheRun(t.Context(), t, f, func(p *Process) {
		p.World.Lock = refusingRunLock{err: fmt.Errorf("held by another run since 5: %w", port.ErrHeld)}
	}, "--apply")
	said := sc.output()
	if code != exit.Busy || !strings.Contains(said, "another gragas run is writing") || len(f.Runs) != 0 {
		t.Fatalf("exit %d, runs %d, said:\n%s", code, len(f.Runs), said)
	}
}

// TestNothingOfTheKitIsImported: this package takes nothing (its tests apart: the plan frames and the exit codes are held to the kit) from the kit's ui
// (A70). The tree is drawn by the Draw function main fills from host/term, and
// the answers by the Terminal port.
func TestNothingOfTheKitIsImported(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(src, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "ui" {
					used[sel.Sel.Name] = true
				}
			}
			return true
		})
	}
	var got []string
	for name := range used {
		got = append(got, name)
	}
	slices.Sort(got)
	if len(got) != 0 {
		t.Errorf("the package uses ui.%v, want none of the kit", got)
	}
}

// TestADryRunShowsThePlanAndEndsDeclinedOnTheApplyLine: the plan is a list of the
// files it would write, then the dry-run footer, then declined with the line that
// applies it, as one screen on standard output (cli.output.7).
func TestADryRunShowsThePlanAndEndsDeclinedOnTheApplyLine(t *testing.T) {
	t.Parallel()
	j, _ := demoteRun(t, nil)
	code, sc := j.run(), j.sc
	if code != exit.Declined || len(sc.out.Shown) != 1 {
		t.Fatalf("exit %d, %d screens; said:\n%s", code, len(sc.out.Shown), j.told())
	}
	bl := sc.out.Shown[0].Blocks()
	if _, ok := bl[len(bl)-2].(model.DryRunFooter); !ok {
		t.Errorf("the block before the closing word is %T, want the dry-run footer", bl[len(bl)-2])
	}
	c, ok := bl[len(bl)-1].(model.Closing)
	if !ok || c.Word() != model.Declined || c.Next() != demoteApply {
		t.Errorf("closing = %+v, want declined with the apply line", bl[len(bl)-1])
	}
}

// TestUnderJSONAPersonSeesNothingOnStdoutAndTheWarningStaysOnStderr: the
// screens are not drawn, the document is the answer, and a warning (here,
// that the shell has no quoting for the apply line) still goes to the
// diagnostics.
func TestUnderJSONAPersonSeesNothingOnStdoutAndTheWarningStaysOnStderr(t *testing.T) {
	t.Parallel()
	j, _ := demoteRun(t, func(p *Process) { p.NoQuoting = errors.New("here: fish.exe has no dialect") }, "--json")
	code, sc := j.run(), j.sc
	if code != exit.Declined || len(sc.out.Shown) != 0 || len(sc.out.Said) != 0 || len(sc.diag.Said) != 1 {
		t.Errorf("exit %d, shown %d, said %q, diagnostics %q", code, len(sc.out.Shown), sc.out.Said, sc.diag.Said)
	}
}

// TestAMistypedCommandIsAnErrorOnStderrWithTheLineToType: the usage code, the
// error and the nearest command on the diagnostics, nothing on stdout.
func TestAMistypedCommandIsAnErrorOnStderrWithTheLineToType(t *testing.T) {
	t.Parallel()
	p, _ := process(t, world(t), "chek")
	code, sc := execute(t.Context(), t, p)
	want := []string{`error: unknown command "chek" for "gragas"`, "       did you mean `gragas check`?"}
	if code != exit.Usage || !slices.Equal(sc.diag.Said, want) || len(sc.out.Shown) != 0 {
		t.Errorf("exit %d, diagnostics %q, shown %d; want the usage code and %q", code, sc.diag.Said, len(sc.out.Shown), want)
	}
}

// TestEveryEndingIsOneOfTheEightWords: the closing words a writing command
// and check end on, each as the screen names it.
func TestEveryEndingIsOneOfTheEightWords(t *testing.T) {
	t.Parallel()
	demote := func(args ...string) func(t *testing.T) (int, screens) {
		return func(t *testing.T) (int, screens) {
			j, _ := demoteRun(t, nil, args...)
			return j.run(), j.sc
		}
	}
	run := func(args ...string) func(t *testing.T) (int, screens) {
		return func(t *testing.T) (int, screens) {
			p, _ := process(t, world(t), args...)
			return execute(t.Context(), t, p)
		}
	}
	for _, tc := range []struct {
		name string
		run  func(t *testing.T) (int, screens)
		code int
		word model.Word
	}{
		{"a dry run", demote(), exit.Declined, model.Declined},
		{"apply", demote("--apply"), exit.Done, model.Done},
		{"a cache dry run", func(t *testing.T) (int, screens) {
			code, sc, _ := cacheRun(t.Context(), t, world(t), nil)
			return code, sc
		}, exit.Done, model.Done},
		{"check with no rulebook and no pin", run("check"), exit.Refused, model.Refused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, sc := tc.run(t)
			if code != tc.code || sc.closing() != tc.word {
				t.Errorf("exit %d and word %q, want %d and %q; said:\n%s", code, sc.closing(), tc.code, tc.word, sc.output())
			}
		})
	}
}

// demoteApply is the line demoteRun's dry run ends on.
const demoteApply = "gragas rule demote go.errors.2 --reason 'not ours' --apply"

// demoteRun is a rule demote of demoteFiles' go.errors.2 with args after it:
// a writing command whose dry run is a plan that ends declined. set, when
// not nil, changes the run before it starts. The builder is its stdout.
func demoteRun(t *testing.T, set func(*Process), args ...string) (*journalProcess, *strings.Builder) {
	t.Helper()
	j := demoteJournal(t, demoteFiles(), append([]string{"rule", "demote", "go.errors.2", "--reason", "not ours"}, args...)...)
	if set != nil {
		world := j.p.World.Lock
		set(&j.p)
		if w, ok := j.p.World.Lock.(lockWrapper); ok && j.p.World.Lock != world {
			w.wrap(world)
		}
	}
	return j, j.p.Stdout.(*strings.Builder)
}
