package apply_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// The run id every test files its journal under.
const runID = "run-1"

// instant is what the fake clock holds: the lock's start time is this.
func instant() time.Time { return time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC) }

// A spy is the call log of the ports a run writes through, in order: the
// order of the calls is what the write path promises (cli.commands.23,
// store.consistency.4), and the fake keeps one log per port.
type spy struct {
	log   []string
	inner port.Ports
}

// newSpy wraps the lock, file journal, writer and tree of w, and answers the ports
// to hand Run.
func newSpy(w *porttest.World) (*spy, port.Ports) {
	s := &spy{inner: w.Ports()}
	p := s.inner
	p.Lock, p.FileJournal, p.Writer, p.Tree = spyLock{s}, spyJournal{s}, spyWriter{s}, spyTree{s}
	return s, p
}

func (s *spy) add(format string, args ...any) { s.log = append(s.log, fmt.Sprintf(format, args...)) }

type spyLock struct{ s *spy }

func (x spyLock) Take(ctx context.Context, r model.Root, w model.Lock) (model.Hold, error) {
	h, err := x.s.inner.Lock.Take(ctx, r, w)
	x.s.add("take %s", w)
	return h, err
}

func (x spyLock) Wait(ctx context.Context, r model.Root, w model.Lock) (model.Hold, error) {
	h, err := x.s.inner.Lock.Wait(ctx, r, w)
	x.s.add("wait %s", w)
	return h, err
}

func (x spyLock) Release(h model.Hold) error {
	x.s.add("release %s", h.Which)
	return x.s.inner.Lock.Release(h)
}

type spyJournal struct{ s *spy }

func (x spyJournal) Begin(r model.Root, run string, extra []byte) (port.FileChange, error) {
	x.s.add("begin %s", run)
	ch, err := x.s.inner.FileJournal.Begin(r, run, extra)
	if err != nil {
		return nil, err
	}
	return spyChange{s: x.s, ch: ch}, nil
}

func (x spyJournal) Recover(r model.Root) error {
	x.s.add("recover")
	return x.s.inner.FileJournal.Recover(r)
}

func (x spyJournal) Runs(r model.Root) ([]model.FileRun, error) { return x.s.inner.FileJournal.Runs(r) }

func (x spyJournal) Forget(r model.Root, run string) error {
	x.s.add("forget %s", run)
	return x.s.inner.FileJournal.Forget(r, run)
}

// spyChange logs each write of a run, its end and its roll-back.
type spyChange struct {
	s  *spy
	ch port.FileChange
}

func (c spyChange) Replace(p string, data []byte, holds string) error {
	c.s.add("replace %s", p)
	return c.ch.Replace(p, data, holds)
}

func (c spyChange) Append(p string, data []byte) error {
	c.s.add("append %s", p)
	return c.ch.Append(p, data)
}

func (c spyChange) Remove(p string) error {
	c.s.add("remove %s", p)
	return c.ch.Remove(p)
}

func (c spyChange) Done() error {
	c.s.add("done")
	return c.ch.Done()
}

func (c spyChange) RollBack() error {
	c.s.add("rollback")
	return c.ch.RollBack()
}

type spyWriter struct{ s *spy }

func (x spyWriter) Replace(r model.Root, p string, data []byte) error {
	x.s.add("writer replace %s", p)
	return x.s.inner.Writer.Replace(r, p, data)
}

func (x spyWriter) LetGo(dir string) error { return x.s.inner.Writer.LetGo(dir) }

func (x spyWriter) ReplaceFrom(r model.Root, p string, src io.Reader) error {
	x.s.add("writer replace-from %s", p)
	return x.s.inner.Writer.ReplaceFrom(r, p, src)
}

func (x spyWriter) Remove(r model.Root, p string) error {
	x.s.add("writer remove %s", p)
	return x.s.inner.Writer.Remove(r, p)
}

type spyTree struct{ s *spy }

func (x spyTree) Read(r model.Root, p string) ([]byte, error) {
	x.s.add("read %s", p)
	return x.s.inner.Tree.Read(r, p)
}

func (x spyTree) ReadWithin(r model.Root, p string, max int64, names port.Names) ([]byte, error) {
	x.s.add("read %s", p)
	return x.s.inner.Tree.ReadWithin(r, p, max, names)
}

func (x spyTree) Open(d string) (model.Root, error)                { return x.s.inner.Tree.Open(d) }
func (x spyTree) Locate(a, m string) (model.Root, error)           { return x.s.inner.Tree.Locate(a, m) }
func (x spyTree) Stat(r model.Root, p string) (model.Entry, error) { return x.s.inner.Tree.Stat(r, p) }
func (x spyTree) Within(r model.Root, a string) (string, error)    { return x.s.inner.Tree.Within(r, a) }
func (x spyTree) Written(r model.Root, a string) (string, error)   { return x.s.inner.Tree.Written(r, a) }
func (x spyTree) OpenIn(r model.Root, d string) (model.Root, error) {
	return x.s.inner.Tree.OpenIn(r, d)
}
func (x spyTree) FS(r model.Root) (fs.FS, error) { return x.s.inner.Tree.FS(r) }
func (x spyTree) List(r model.Root, d string, sc model.Scope) ([]model.Entry, error) {
	return x.s.inner.Tree.List(r, d, sc)
}

// An edit is one file of the test-only plan type: the content it should hold,
// replaced whole, or the line it should end with, appended.
type edit struct {
	path, data string
	appendLine bool
	// drop takes the file away: its goal is that it is not there.
	drop bool
}

// A testPlan is the test-only plan type that drives Run (no command uses it).
// It edits files of a root and reads the others it names as inputs. An edit
// whose file already holds its goal is left out of the delta, so a plan of
// edits that all hold is the empty delta, as a retire of a retired rule is.
type testPlan struct {
	w      *porttest.World
	root   model.Root
	inputs []string
	edits  []edit
	// yes, when set, adds a record appended to history.jsonl.
	yes bool
	// moved runs after the plan read the tree and before it answers: the
	// tree moving under the plan.
	moved func()
	// at, when set, is the time of the yes the plan holds; the default is instant().
	at func() time.Time
}

func (tp testPlan) now() time.Time {
	if tp.at != nil {
		return tp.at()
	}
	return instant()
}

func (tp testPlan) holds(e edit) bool {
	cur, ok := tp.w.File(tp.root, e.path)
	if e.drop {
		return !ok
	}
	if e.appendLine {
		return ok && (strings.HasSuffix(cur, e.data+"\n"))
	}
	return ok && cur == e.data
}

func (tp testPlan) digest(p string) model.Digest {
	cur, ok := tp.w.File(tp.root, p)
	if !ok {
		return ""
	}
	return apply.DigestBytes([]byte(cur))
}

func (tp testPlan) plan(context.Context) (model.Plan, error) {
	var pl model.Plan
	paths := append([]string(nil), tp.inputs...)
	for _, e := range tp.edits {
		paths = append(paths, e.path)
		if !tp.holds(e) {
			pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + e.path, Field: "content", After: e.data})
		}
	}
	if tp.yes {
		paths = append(paths, "history.jsonl")
		pl.Yes = &model.Yes{Who: "A Person <a@example.test>", At: tp.now().Unix(), Command: "gragas test --apply"}
	}
	for _, p := range paths {
		pl.Inputs = append(pl.Inputs, model.Input{Path: p, Digest: tp.digest(p)})
	}
	if tp.moved != nil {
		tp.moved()
	}
	return pl, nil
}

func (tp testPlan) render(d model.Delta) ([]model.Target, error) {
	var out []model.Target
	for _, e := range tp.edits {
		if tp.holds(e) {
			continue
		}
		out = append(out, model.Target{Path: e.path, Before: tp.digest(e.path), Data: []byte(e.data), Append: e.appendLine, Delete: e.drop})
	}
	return out, nil
}

func (tp testPlan) record(y model.Yes) (model.Target, error) {
	line := fmt.Sprintf(`{"who":%q,"at":%d,"plan":%q,"command":%q}`, y.Who, y.At, y.Plan, y.Command)
	return model.Target{Path: "history.jsonl", Before: tp.digest("history.jsonl"), Data: []byte(line), Append: true}, nil
}

// spec is the Spec that runs tp.
func (tp testPlan) spec() apply.Spec {
	s := apply.Spec{
		Command: "gragas test --apply", Engine: "v0.0.0-test", Run: runID,
		Scope: []string{"rules/*.yaml", "history.jsonl", "state/*"},
		Plan:  tp.plan, Render: tp.render,
	}
	if tp.yes {
		s.Record = tp.record
	}
	return s
}

// fixture is a rulebook root with the files the tests edit, a fixed clock, a
// spy and the ports to run through.
type fixture struct {
	t    *testing.T
	w    *porttest.World
	root model.Root
	spy  *spy
	p    port.Ports
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Instant(instant())
	root := w.Seed("/work/rulebook", map[string]string{
		"identity.yaml":    "name: demo\n",
		"rules/a.yaml":     "status: active\n",
		"rules/b.yaml":     "status: active\n",
		"history.jsonl":    `{"n":1}` + "\n",
		"state/waive.yaml": "waivers: []\n",
	})
	s, p := newSpy(w)
	return &fixture{t: t, w: w, root: root, spy: s, p: p}
}

func (f *fixture) plan(edits ...edit) testPlan {
	return testPlan{w: f.w, root: f.root, edits: edits}
}

func (f *fixture) run(s apply.Spec) apply.Outcome {
	f.t.Helper()
	return apply.Run(f.t.Context(), f.p, f.root, s)
}

// runs are the file journal's runs of the fixture's root, newest first, as
// the fake kept them.
func (f *fixture) runs() []model.FileRun {
	f.t.Helper()
	runs, err := f.inner().FileJournal.Runs(f.root)
	if err != nil {
		f.t.Fatalf("Runs: %v", err)
	}
	return runs
}

// runOf is the run named id, which the test fails without.
func (f *fixture) runOf(id string) model.FileRun {
	f.t.Helper()
	for _, r := range f.runs() {
		if r.ID == id {
			return r
		}
	}
	f.t.Fatalf("the journal holds no run %s", id)
	return model.FileRun{}
}

func (f *fixture) inner() port.Ports { return f.spy.inner }

// content is the file at p now, "<absent>" when it is not there.
func (f *fixture) content(p string) string {
	c, ok := f.w.File(f.root, p)
	if !ok {
		return "<absent>"
	}
	return c
}

// wantDone fails the test unless the run ended done.
func wantDone(t *testing.T, o apply.Outcome) {
	t.Helper()
	if o.Word != model.Done {
		t.Fatalf("ended %q (refusal %v, failure %v, cause %v), want done", o.Word, o.Refusal, o.Failure, o.Cause)
	}
}

// a spent-error that a test's wrapped port answers.
var errBoom = errors.New("boom")

// killed is what a killing change panics with: the process dying there.
type killed struct{}

// A killingJournal begins runs that write through to the journal and, once
// left writes have landed, panic, as a process killed right after a write:
// nothing of the run after that point happens, and the lock goes with the
// process.
type killingJournal struct {
	port.FileJournal
	left *int
}

func (k killingJournal) Begin(r model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := k.FileJournal.Begin(r, run, extra)
	if err != nil {
		return nil, err
	}
	return killingChange{FileChange: ch, left: k.left}, nil
}

type killingChange struct {
	port.FileChange
	left *int
}

func (k killingChange) Replace(p string, data []byte, holds string) error {
	return k.tick(k.FileChange.Replace(p, data, holds))
}

func (k killingChange) Append(p string, data []byte) error {
	return k.tick(k.FileChange.Append(p, data))
}

func (k killingChange) Remove(p string) error { return k.tick(k.FileChange.Remove(p)) }

func (k killingChange) tick(err error) error {
	if err != nil {
		return err
	}
	if *k.left--; *k.left == 0 {
		panic(killed{})
	}
	return nil
}

// interrupt runs s as the run id run, killed once n files are written: its
// run stays open and the files it wrote stay written, as a process killed
// there leaves them.
func (f *fixture) interrupt(run string, n int, s apply.Spec) {
	f.t.Helper()
	p, left := f.p, n
	p.FileJournal = killingJournal{FileJournal: p.FileJournal, left: &left}
	s.Run = run
	defer func() {
		v := recover()
		if v != nil && v != (killed{}) {
			panic(v)
		}
		if v == nil {
			f.t.Fatalf("run %s was not killed after %d writes", run, n)
		}
		f.w.Kill(f.root)
	}()
	apply.Run(f.t.Context(), p, f.root, s)
}

// A hookJournal is a file journal that can fail Begin, and can wrap each
// change it begins, to fail or to meddle with one of its calls.
type hookJournal struct {
	port.FileJournal
	// begin, when set, is what Begin answers, and nothing is begun.
	begin error
	// wrap, when set, wraps each change Begin answers.
	wrap func(port.FileChange) port.FileChange
}

func (h hookJournal) Begin(r model.Root, run string, extra []byte) (port.FileChange, error) {
	if h.begin != nil {
		return nil, h.begin
	}
	ch, err := h.FileJournal.Begin(r, run, extra)
	if err != nil || h.wrap == nil {
		return ch, err
	}
	return h.wrap(ch), nil
}

// A hookChange is a change whose calls go through hooks. A hook is handed
// the real call and answers the error of the call: it may make it first,
// after, or not at all. A hook left nil makes the real call.
type hookChange struct {
	port.FileChange
	// write is the hook of Replace, Append and Remove, with the verb and path.
	write          func(verb, p string, do func() error) error
	done, rollBack func(do func() error) error
}

func (c hookChange) wrote(verb, p string, do func() error) error {
	if c.write == nil {
		return do()
	}
	return c.write(verb, p, do)
}

func (c hookChange) Replace(p string, data []byte, holds string) error {
	return c.wrote("replace", p, func() error { return c.FileChange.Replace(p, data, holds) })
}

func (c hookChange) Append(p string, data []byte) error {
	return c.wrote("append", p, func() error { return c.FileChange.Append(p, data) })
}

func (c hookChange) Remove(p string) error {
	return c.wrote("remove", p, func() error { return c.FileChange.Remove(p) })
}

func (c hookChange) Done() error {
	if c.done == nil {
		return c.FileChange.Done()
	}
	return c.done(c.FileChange.Done)
}

func (c hookChange) RollBack() error {
	if c.rollBack == nil {
		return c.FileChange.RollBack()
	}
	return c.rollBack(c.FileChange.RollBack)
}

// hook puts hc, with each change filled in, between the run and the journal.
func (f *fixture) hook(h hookChange) {
	f.p.FileJournal = hookJournal{FileJournal: f.p.FileJournal, wrap: func(ch port.FileChange) port.FileChange {
		h.FileChange = ch
		return h
	}}
}

// hex is the SHA-256 in lower-case hex of s, as a kept file names its bytes.
func hex(s string) string { return digest.Hex([]byte(s)) }

// earlier is a run, run-0, that ended done over state/waive.yaml, so that a
// journal a refusal leaves is shown unchanged against one that is not empty.
// It forgets the calls and the writes it made, and answers the runs.
func (f *fixture) earlier() []model.FileRun {
	f.t.Helper()
	s := f.plan(edit{path: "state/waive.yaml", data: "waivers: [src/old]\n"}).spec()
	s.Run = "run-0"
	wantDone(f.t, f.run(s))
	return f.quiet()
}

// quiet forgets the calls and the writes so far, and answers the runs.
func (f *fixture) quiet() []model.FileRun {
	f.t.Helper()
	f.spy.log, f.w.Writes = nil, nil
	return f.runs()
}

// wantUntouched fails the test unless the journal holds the runs it held
// before, deeply, nothing was written, and the run never called Begin,
// Recover or Forget: a refusal changes nothing.
func (f *fixture) wantUntouched(before []model.FileRun) {
	f.t.Helper()
	if got := f.runs(); !reflect.DeepEqual(got, before) {
		f.t.Errorf("the journal's runs changed: got %s, want %s", brief(got), brief(before))
	}
	if w := f.w.Writes; len(w) != 0 {
		f.t.Errorf("wrote %v", w)
	}
	for _, c := range f.spy.log {
		if strings.HasPrefix(c, "begin ") || c == "recover" || strings.HasPrefix(c, "forget ") {
			f.t.Errorf("the run called %q, in the calls %q", c, f.spy.log)
		}
	}
}

// open is the run ids of the root's open runs, oldest first.
func (f *fixture) open() []string {
	f.t.Helper()
	open, err := apply.Open(f.t.Context(), f.inner(), f.root)
	if err != nil {
		f.t.Fatalf("Open: %v", err)
	}
	var ids []string
	for _, o := range open {
		ids = append(ids, o.Run)
	}
	return ids
}

// snapshot is every path of paths with what it holds now, "<absent>" for
// one that is not there.
func (f *fixture) snapshot(paths ...string) map[string]string {
	out := map[string]string{}
	for _, p := range paths {
		out[p] = f.content(p)
	}
	return out
}

// fixturePaths are the files newFixture seeds, and the one the tests make.
func fixturePaths() []string {
	return []string{"identity.yaml", "rules/a.yaml", "rules/b.yaml", "history.jsonl", "state/waive.yaml", "state/new.yaml"}
}

// brief is the runs in a line: each run's id and outcome, "open" for none.
func brief(runs []model.FileRun) string {
	var out []string
	for _, r := range runs {
		o := r.Outcome
		if o == "" {
			o = "open"
		}
		out = append(out, r.ID+" "+o)
	}
	return "[" + strings.Join(out, ", ") + "]"
}
