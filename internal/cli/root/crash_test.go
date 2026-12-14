package root

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
}

func (r *panicRun) Change(string) { panic(boom) }

// sweepPanics is a file journal whose forget, the sweep's one write, panics.
type sweepPanics struct{ port.FileJournal }

func (sweepPanics) Forget(model.Root, string) error { panic(boom) }

func (r *panicRun) Finish(code int, word, what string) {
	r.finished, r.code, r.word = true, code, word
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

// crashingTree is a tree whose opening panics: a fault of guard edit's own,
// one that no error says.
type crashingTree struct{ port.Tree }

func (crashingTree) Open(string) (model.Root, error) { panic(boom) }

// TestAPanicInGuardEditEndsRefusedNeverFailed: guard edit carries
// kit.FailsClosed, so its panic, recovered once at the root, ends refused,
// exit 5, with the line to type; the trace and the two lines the hook hands
// the agent are on standard error, and under --json the answer is one
// document that says refused (Q6).
// Risk: a crashed guard that an agent's hook reads as a pass.
func TestAPanicInGuardEditEndsRefusedNeverFailed(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"guard", "edit"}, {"guard", "edit", "--json"}} {
		p, out := process(t, world(t), args...)
		p, sc := attach(t, p)
		root := seededRoot(sc)
		p.World.Tree = crashingTree{p.World.Tree}
		code := Execute(t.Context(), p)
		diag := strings.Join(sc.diag.Said, "\n")
		if code != exit.Refused {
			t.Fatalf("%v: exit %d, want %d (refused), never 0 or failed", args, code, exit.Refused)
		}
		// The crash is in Open, so the guard has no root to journal in: no
		// line, and standard error says why (as ruled).
		if !strings.Contains(diag, "No refusal is journalled: the crash came before the rulebook's root was opened") {
			t.Errorf("%v: standard error does not say why nothing is journalled:\n%s", args, diag)
		}
		if recs := crashRecords(t, sc, root); len(recs) != 0 {
			t.Errorf("%v: a crash before the root was open wrote %d journal lines", args, len(recs))
		}
		if !strings.Contains(diag, boom) || !strings.Contains(diag, "goroutine") ||
			!strings.Contains(diag, "refused: `gragas guard edit` hit a bug and stopped: "+boom+", so what it was asked is refused") ||
			!strings.Contains(diag, "instead: report the fault") {
			t.Errorf("%v: standard error:\n%s", args, diag)
		}
		if len(args) == 2 {
			if said := sc.output(); sc.closing() != model.Refused || !strings.Contains(said, "report the fault") || strings.Contains(said, "goroutine") {
				t.Errorf("the ending is %q, said:\n%s", sc.closing(), said)
			}
			continue
		}
		var doc struct {
			Ended string `json:"ended"`
		}
		dec := json.NewDecoder(strings.NewReader(out.String()))
		if err := dec.Decode(&doc); err != nil || dec.More() || doc.Ended != string(model.Refused) || strings.Contains(out.String(), "goroutine") {
			t.Errorf("under --json: %v, %+v\n%s", err, doc, out)
		}
	}
}

// TestOnlyTheGuardsFailClosed: the annotation that turns a crash into a
// refusal is on guard edit and guard staged and on no other command, so no
// other crash hides as a no.
func TestOnlyTheGuardsFailClosed(t *testing.T) {
	t.Parallel()
	var found []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if _, ok := c.Annotations[kit.FailsClosed]; ok {
			found = append(found, c.CommandPath())
		}
		for _, k := range c.Commands() {
			walk(k)
		}
	}
	walk(tree(t))
	if want := []string{"gragas guard edit", "gragas guard staged"}; !slices.Equal(found, want) {
		t.Errorf("fails-closed on %v, want only %v", found, want)
	}
}

// TestNoCommandRecoversBesideTheRoot: the tree has one recover, in this
// package's Execute; a command never recovers on its own.
func TestNoCommandRecoversBesideTheRoot(t *testing.T) {
	t.Parallel()
	top := filepath.Join("..", "..", "..")
	var sites []string
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(top, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			src, perr := parser.ParseFile(token.NewFileSet(), p, nil, 0)
			if perr != nil {
				return fmt.Errorf("parse %s: %w", p, perr)
			}
			ast.Inspect(src, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok {
					if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "recover" {
						rel, _ := filepath.Rel(top, p)
						sites = append(sites, filepath.ToSlash(rel))
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(sites) != 1 || sites[0] != "internal/cli/root/root.go" {
		t.Errorf("recover() is called in %v, want only internal/cli/root/root.go", sites)
	}
}

// openedTree is a tree that opens its root and panics at the first read
// after: a fault of guard edit's own, once the guard has a root to journal in.
type openedTree struct{ port.Tree }

func (openedTree) Locate(string, string) (model.Root, error)                   { panic(boom) }
func (openedTree) Read(model.Root, string) ([]byte, error)                     { panic(boom) }
func (openedTree) Stat(model.Root, string) (model.Entry, error)                { panic(boom) }
func (openedTree) List(model.Root, string, model.Scope) ([]model.Entry, error) { panic(boom) }
func (openedTree) OpenIn(model.Root, string) (model.Root, error)               { panic(boom) }
func (openedTree) FS(model.Root) (fs.FS, error)                                { panic(boom) }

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

// checkCrash holds the one run a crashed guard kept to what it must be: ended
// done at once, with the word crash and the command in its extra, a run named
// guard-, no file kept and no word of the panic's own text.
func checkCrash(t *testing.T, args []string, r model.FileRun, command string) {
	t.Helper()
	e := coreapi.ExtraOf(r)
	if r.Outcome != "done" || e.Command != command || e.Word != "crash" || !strings.HasPrefix(r.ID, "guard-") ||
		!strings.Contains(string(e.Detail), command) || len(r.Kept) != 0 {
		t.Errorf("%v: the run is %+v, extra %+v", args, r, e)
	}
	if strings.Contains(string(e.Detail), boom) || strings.Contains(string(r.Extra), boom) {
		t.Errorf("%v: the run holds the panic's text: %s", args, r.Extra)
	}
}

// TestAPanicInGuardEditJournalsItsRefusalOnceTheRootIsOpen: a guard
// edit that crashes after it opened the rulebook's root ends refused, exit 5,
// with one journal line: a close under the guard's run, outcome refused, the
// cause a crash, the command named, and no word of the panic's own text.
// Risk: a crashed guard that refuses the edit and keeps the refusal nowhere
// but the agent's standard error.
func TestAPanicInGuardEditJournalsItsRefusalOnceTheRootIsOpen(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"guard", "edit"}, {"guard", "edit", "--json"}} {
		p, _ := process(t, world(t), args...)
		p, sc := attach(t, p)
		root := seededRoot(sc)
		p.World.Tree = openedTree{p.World.Tree}
		if code := Execute(t.Context(), p); code != exit.Refused {
			t.Fatalf("%v: exit %d, want %d (refused)", args, code, exit.Refused)
		}
		if diag := strings.Join(sc.diag.Said, "\n"); strings.Contains(diag, "No refusal is journalled") || strings.Contains(diag, "could not be journalled") {
			t.Errorf("%v: standard error says the refusal is not kept:\n%s", args, diag)
		}
		recs := crashRecords(t, sc, root)
		if len(recs) != 1 {
			t.Fatalf("%v: %d journal lines, want the one refusal", args, len(recs))
		}
		checkCrash(t, args, recs[0], "gragas guard edit")
	}
}

// crashingHistory is a repository whose first read panics: a fault of guard
// staged's own, after its root is open.
type crashingHistory struct{ port.History }

func (crashingHistory) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	panic(boom)
}

// TestAPanicInGuardStagedJournalsItsRefusalOnceTheRootIsOpen: guard staged fails closed as guard edit does. A crash after it
// opened the rulebook's root ends refused, exit 5, with one journal line, a
// close under the guard's run that names guard staged, outcome refused, the
// cause a crash and no word of the panic's own text; a crash before the root
// is open journals nothing and says so.
// Risk: a crashed commit hook that refuses the commit and keeps the refusal
// nowhere, or keeps it under guard edit's name.
func TestAPanicInGuardStagedJournalsItsRefusalOnceTheRootIsOpen(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"guard", "staged"}, {"guard", "staged", "--json"}} {
		p, _ := process(t, world(t), args...)
		p, sc := attach(t, p)
		root := seededRoot(sc)
		p.History = func(string) (port.History, error) { return crashingHistory{}, nil }
		if code := Execute(t.Context(), p); code != exit.Refused {
			t.Fatalf("%v: exit %d, want %d (refused)", args, code, exit.Refused)
		}
		diag := strings.Join(sc.diag.Said, "\n")
		if !strings.Contains(diag, boom) || strings.Contains(diag, "No refusal is journalled") || strings.Contains(diag, "could not be journalled") {
			t.Errorf("%v: the crash is not the planted one, or the refusal is not kept:\n%s", args, diag)
		}
		recs := crashRecords(t, sc, root)
		if len(recs) != 1 {
			t.Fatalf("%v: %d journal lines, want the one refusal", args, len(recs))
		}
		checkCrash(t, args, recs[0], "gragas guard staged")
		if strings.Contains(string(coreapi.ExtraOf(recs[0]).Detail), "guard edit") {
			t.Errorf("%v: the run is kept under guard edit's name: %s", args, recs[0].Extra)
		}
	}

	p, _ := process(t, world(t), "guard", "staged")
	p, sc := attach(t, p)
	root := seededRoot(sc)
	p.World.Tree = crashingTree{p.World.Tree}
	if code := Execute(t.Context(), p); code != exit.Refused {
		t.Fatalf("a crash before the root: exit %d, want %d (refused)", code, exit.Refused)
	}
	if diag := strings.Join(sc.diag.Said, "\n"); !strings.Contains(diag, "No refusal is journalled: the crash came before the rulebook's root was opened") {
		t.Errorf("standard error does not say why nothing is journalled:\n%s", diag)
	}
	if recs := crashRecords(t, sc, root); len(recs) != 0 {
		t.Errorf("a crash before the root was open wrote %d journal lines", len(recs))
	}
}

// TestAPanicOfACommandThatDoesNotFailClosedJournalsNothing: a crash of
// a command with no kit.FailsClosed ends failed, exit 1, and writes no
// journal line, so only a fail-closed command's crash is a refusal kept.
func TestAPanicOfACommandThatDoesNotFailClosedJournalsNothing(t *testing.T) {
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

// failingHistory is a repository whose reads fail, as a damaged object store
// or a git that will not start answers.
type failingHistory struct{ port.History }

func (failingHistory) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	return nil, errors.New("the object store is damaged")
}

// TestAHistoryGuardStagedCannotReadIsRefusedAndJournalled: a
// repository guard staged cannot read ends refused, exit 5, saying so with the
// cause, never done or failed, and journals one run with the word refused,
// done at once and keeping no file.
// Risk: a commit hook that lets a change through because it could not see it.
func TestAHistoryGuardStagedCannotReadIsRefusedAndJournalled(t *testing.T) {
	t.Parallel()
	p, _ := process(t, world(t), "guard", "staged")
	p, sc := attach(t, p)
	root := seededRoot(sc)
	p.History = func(string) (port.History, error) { return failingHistory{}, nil }
	if code := Execute(t.Context(), p); code != exit.Refused {
		t.Fatalf("exit %d, want %d (refused)", code, exit.Refused)
	}
	diag := strings.Join(sc.diag.Said, "\n")
	if !strings.Contains(diag, "the repository could not be read, so the staged change is refused") || !strings.Contains(diag, "the object store is damaged") {
		t.Errorf("standard error does not say the repository could not be read, and why:\n%s", diag)
	}
	recs := crashRecords(t, sc, root)
	if len(recs) != 1 {
		t.Fatalf("the journal holds the runs %+v, want the one refusal", recs)
	}
	if e := coreapi.ExtraOf(recs[0]); e.Command != "gragas guard staged" || e.Word != "refused" || recs[0].Outcome != model.RunDone || len(recs[0].Kept) != 0 || !strings.Contains(string(e.Detail), "could not be read") {
		t.Errorf("the run is %+v with the extra %+v, want guard staged refused, done, keeping no file, saying why", recs[0], e)
	}
}
