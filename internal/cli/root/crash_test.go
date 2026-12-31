package root

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// boom is the panic the planted run raises.
const boom = "planted panic"

// panicRuns hands out a run record that is open and then panics at the first
// change, which is a write made under the lock.
type panicRuns struct {
	inner  port.Runs
	opened *panicRun
}

func (r *panicRuns) Begin(path string, argv []string, build string) port.Run {
	r.opened = &panicRun{Run: r.inner.Begin(path, argv, build)}
	return r.opened
}

type panicRun struct {
	port.Run
	finished   bool
	code       int
	word       string
	finishedAt int
	what       string
}

func (r *panicRun) Change(string) { panic(boom) }

// sweepPanics is a file journal whose forget, the sweep's one write, panics.
type sweepPanics struct{ port.FileJournal }

func (sweepPanics) Forget(model.Root, string) error { panic(boom) }

func (r *panicRun) Finish(code int, word, what string) {
	r.finished, r.code, r.word, r.what = true, code, word, what
	r.finishedAt++
	r.Run.Finish(code, word, what)
}

// TestAPanicEndsOnFailedWithTheTraceOnStderrAlone: a panic under the write
// lock is recovered once, at the root. The run ends on "failed" with the run
// id and a code that is never 0, the trace is on standard error and not in
// the answer, the lock is released once and the run record is closed.
// Risk: a crash a hook reads as a pass, or a lock held by a dead run.
func TestAPanicEndsOnFailedWithTheTraceOnStderrAlone(t *testing.T) {
	t.Parallel()
	runs, l := &panicRuns{}, &countingLock{}
	code, sc, _ := cacheRun(t.Context(), t, world(t), func(p *Process) {
		runs.inner, p.Runs, p.World.Lock = p.Runs, runs, l
	}, "--apply")
	out, diag := sc.output(), strings.Join(sc.diag.Said, "\n")
	if code == exit.Done || code != exit.Failed {
		t.Fatalf("exit %d, want %d (failed), never 0", code, exit.Failed)
	}
	if sc.closing() != model.Failed || !strings.Contains(out, "hit a bug and stopped") || !strings.Contains(out, "cache clear") {
		t.Errorf("the ending is %q, said:\n%s", sc.closing(), out)
	}
	if strings.Contains(out, "goroutine") || !strings.Contains(diag, "goroutine") || !strings.Contains(diag, boom) {
		t.Errorf("the trace belongs on stderr alone; stdout:\n%s\nstderr:\n%s", out, diag)
	}
	if taken, released := l.of(model.RunLock); taken != 1 || released != 1 {
		t.Errorf("run lock taken %d, released %d; want the one lock released once", taken, released)
	}
	if taken, released := l.of(model.LogLock); taken != released {
		t.Errorf("log lock taken %d, released %d; want each released", taken, released)
	}
	if r := runs.opened; r == nil || !r.finished || r.finishedAt != 1 || r.code != exit.Failed || r.word != string(model.Failed) {
		t.Errorf("the run record = %+v, want closed once on failed", runs.opened)
	}
}

// TestAPanicUnderJSONIsOneDocument: under --json the answer is the one
// document and says failed; the trace stays on stderr.
func TestAPanicUnderJSONIsOneDocument(t *testing.T) {
	t.Parallel()
	runs, l := &panicRuns{}, &countingLock{}
	// Under --json cache clear lists no change a line at a time, so the
	// panic is the sweep's: still under the run lock, with the record open.
	code, sc, out := cacheRun(t.Context(), t, world(t), func(p *Process) {
		runs.inner, p.Runs, p.World.Lock, p.World.FileJournal = p.Runs, runs, l, sweepPanics{p.World.FileJournal}
	}, "--apply", "--json")
	if code != exit.Failed {
		t.Fatalf("exit %d, want %d; answered:\n%s", code, exit.Failed, out)
	}
	var doc struct {
		Ended string `json:"ended"`
		Run   string `json:"run"`
		Error *struct {
			Kind string `json:"kind"`
			Msg  string `json:"msg"`
		} `json:"error"`
	}
	dec := json.NewDecoder(strings.NewReader(out.String()))
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("stdout is not a document: %v\n%s", err, out)
	}
	if dec.More() {
		t.Errorf("stdout holds more than one document:\n%s", out)
	}
	if doc.Ended != string(model.Failed) || doc.Error == nil || doc.Error.Kind != kindFailed || !strings.Contains(doc.Error.Msg, "hit a bug") {
		t.Errorf("document = %+v\n%s", doc, out)
	}
	if strings.Contains(out.String(), "goroutine") || !strings.Contains(strings.Join(sc.diag.Said, "\n"), "goroutine") {
		t.Errorf("the trace belongs on stderr alone; stdout:\n%s", out)
	}
	if taken, released := l.of(model.RunLock); taken != 1 || released != 1 || runs.opened == nil || runs.opened.finishedAt != 1 {
		t.Errorf("run lock taken %d, released %d, record %+v", taken, released, runs.opened)
	}
}

// stacked is a panic value whose text holds a stack of its own, as coreapi's
// jobPanic does.
type stacked struct{}

func (stacked) String() string { return boom + "\n\ngoroutine 7 [running]:\njob.go:1" }

// sweepStacked is a file journal whose forget panics with stacked.
type sweepStacked struct{ port.FileJournal }

func (sweepStacked) Forget(model.Root, string) error { panic(stacked{}) }

// TestAPanicThatCarriesItsStackIsSaidLineByLine: under --json a panic whose
// text is many lines is said on standard error one line at a time, and the
// document keeps the first alone.
// Risk: a job's stack folded into one escaped line that nobody can read.
func TestAPanicThatCarriesItsStackIsSaidLineByLine(t *testing.T) {
	t.Parallel()
	runs, l := &panicRuns{}, &countingLock{}
	code, sc, out := cacheRun(t.Context(), t, world(t), func(p *Process) {
		runs.inner, p.Runs, p.World.Lock, p.World.FileJournal = p.Runs, runs, l, sweepStacked{p.World.FileJournal}
	}, "--apply", "--json")
	if code != exit.Failed {
		t.Fatalf("exit %d, want %d; answered:\n%s", code, exit.Failed, out)
	}
	for _, line := range []string{"panic: " + boom, "goroutine 7 [running]:", "job.go:1"} {
		if !slices.Contains(sc.diag.Said, line) {
			t.Errorf("stderr has no line %q:\n%q", line, sc.diag.Said)
		}
	}
	if strings.Contains(out.String(), "goroutine 7") || !strings.Contains(out.String(), boom) {
		t.Errorf("the document takes the first line alone:\n%s", out)
	}
}

// crashingTree is a tree whose opening panics: a fault that no error says.
type crashingTree struct{ port.Tree }

func (crashingTree) Open(string) (model.Root, error) { panic(boom) }

// TestNoCommandRecoversBesideTheRoot: the tree has one recover that handles a
// panic, in this package's Execute; a command never recovers on its own.
// coreapi's sideBySide, watch's While and main's under handle nothing: each
// carries a panic from its goroutine to the caller, a job's, a look's and a
// settings read's. The plugin host's three answer a panic of wazero's as an
// error: its compiler panics where the system refuses it memory, so started
// covers the making of a runtime and recovered the compile of a module;
// instantiated covers the instantiation of one. Its compileAhead, which works
// beside the calls, drops a panic of gragas's own passes over a module and
// leaves the plugin as it was: the call that needs the module meets that panic
// on the command's goroutine, where Execute says it, and with no recover there
// it would end the program past the command's defers, its lock's among them.
func TestNoCommandRecoversBesideTheRoot(t *testing.T) {
	t.Parallel()
	top := filepath.Join("..", "..", "..")
	var sites []string
	for _, dir := range []string{"internal", "cmd"} {
		for _, e := range repotest.List(t, top, dir) {
			p := filepath.Join(top, filepath.FromSlash(e.Path))
			if e.Dir || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				continue
			}
			src, perr := parser.ParseFile(token.NewFileSet(), p, nil, 0)
			if perr != nil {
				t.Fatalf("parse %s: %v", p, perr)
			}
			rel, _ := filepath.Rel(top, p)
			for _, d := range src.Decls {
				in := ""
				if fn, ok := d.(*ast.FuncDecl); ok {
					in = fn.Name.Name
				}
				ast.Inspect(d, func(n ast.Node) bool {
					if c, ok := n.(*ast.CallExpr); ok {
						if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "recover" {
							sites = append(sites, filepath.ToSlash(rel)+" "+in)
						}
					}
					return true
				})
			}
		}
	}
	want := []string{
		"cmd/gragas/main.go under",
		"internal/cli/root/root.go caught",
		"internal/core/api/side_by_side.go sideBySide",
		"internal/host/plugin/ahead.go compileAhead",
		"internal/host/plugin/call.go instantiated",
		"internal/host/plugin/pick.go recovered",
		"internal/host/plugin/pick.go started",
		"internal/watch/watch.go While",
	}
	slices.Sort(sites)
	if !slices.Equal(sites, want) {
		t.Errorf("recover() is called in %v, want only %v", sites, want)
	}
}

// seededRoot is the working folder of an attached run, seeded with one
// rulebook file, so a command can open it as its root, and the instant the
// guard names a run of its own by.
func seededRoot(sc screens) model.Root {
	sc.out.Instant(time.Unix(clock, 0))
	return sc.out.Seed(".", map[string]string{"rulebook/parts.yaml": "part: x\n"})
}

// crashRecords is the runs of the file journal of root after a run.
func crashRecords(t *testing.T, sc screens, root model.Root) []model.FileRun {
	t.Helper()
	runs, err := sc.out.Ports().FileJournal.Runs(root)
	if err != nil {
		t.Fatalf("the journal reads: %v", err)
	}
	return runs
}

// TestAPanicOfACommandJournalsNothing: a crash of a command ends failed,
// exit 1, and writes no journal line.
func TestAPanicOfACommandJournalsNothing(t *testing.T) {
	t.Parallel()
	p, _ := process(t, world(t), "journal", "list")
	p, sc := attach(t, p)
	root := seededRoot(sc)
	p.World.Tree = crashingTree{p.World.Tree}
	if code := Execute(t.Context(), p); code != exit.Failed || exit.Failed != 1 {
		t.Fatalf("exit %d, want 1 (failed)", code)
	}
	if said := strings.Join(sc.diag.Said, "\n"); !strings.Contains(said, boom) {
		t.Errorf("the crash is not the planted one; standard error:\n%s", said)
	}
	if recs := crashRecords(t, sc, root); len(recs) != 0 {
		t.Errorf("a crash that is not a refusal wrote %d journal lines: %+v", len(recs), recs)
	}
}
