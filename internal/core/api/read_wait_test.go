package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// begins is a journal that runs a test's own step before each Begin, with the
// count of the Begins so far.
type begins struct {
	port.FileJournal
	n      *int
	before func(int)
}

func (b begins) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	*b.n++
	if b.before != nil {
		b.before(*b.n)
	}
	return b.FileJournal.Begin(root, run, extra)
}

// later is a clock one nanosecond on.
type later struct{ port.Clock }

func (l later) Now() time.Time { return l.Clock.Now().Add(1) }

// refusingLock answers every Take with an error that is not ErrHeld.
type refusingLock struct{ port.Lock }

func (refusingLock) Take(context.Context, model.Root, model.Lock) (model.Hold, error) {
	return model.Hold{}, errors.New("the folder is another account's")
}

func extraOf(t *testing.T, e model.RunExtra) []byte {
	t.Helper()
	data, err := apply.ExtraBytes(e)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// beginRead begins a read's run on root and leaves it live.
func beginRead(t *testing.T, w *porttest.World, root model.Root, id string) port.FileChange {
	t.Helper()
	extra := extraOf(t, model.RunExtra{Command: "check", Engine: "t", Detail: []byte(`{"read":"lint-a"}`)})
	ch, err := w.Ports().FileJournal.Begin(root, id, extra)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

func openRuns(t *testing.T, w *porttest.World, root model.Root) []string {
	t.Helper()
	runs, err := w.Ports().FileJournal.Runs(root)
	if err != nil {
		t.Fatal(err)
	}
	var open []string
	for _, r := range runs {
		if r.Outcome == "" {
			open = append(open, r.ID)
		}
	}
	return open
}

type waitRow struct {
	w       projWorld
	l       project.Loaded
	a       coreapi.ProjectAsk
	begins  int
	before  func(int)
	notices int
}

// newWaitRow is a project whose check reads one tool, waiting a short bound.
func newWaitRow(t *testing.T) *waitRow {
	t.Helper()
	w, l, a := stateRecordWorld(t, "", map[string]string{})
	row := &waitRow{w: w, l: l, a: a}
	reads := coreapi.NewReads(w.Ports().Lock)
	reads.Bound, reads.Step = 40*time.Millisecond, time.Millisecond
	reads.Waiting = func() { row.notices++ }
	row.a.Plugins.Reads = reads
	row.a.Plugins.FileJournal = begins{FileJournal: a.Plugins.FileJournal, n: &row.begins, before: func(n int) {
		if row.before != nil {
			row.before(n)
		}
	}}
	return row
}

// why is the reason the check gave for not reading lint-a, empty where it read
// it.
func (r *waitRow) why(t *testing.T) string {
	t.Helper()
	got, err := checkIn(t, r.w, r.l, r.a)
	if err != nil {
		t.Fatal(err)
	}
	n, ok := rowOf(got, "lint-a")
	if !ok {
		return ""
	}
	return n.Msg
}

// TestAKilledReadIsRolledBackByTheNextCheck: a check that died inside a read
// leaves a run that kept no file; the next check rolls it back and reads.
func TestAKilledReadIsRolledBackByTheNextCheck(t *testing.T) {
	t.Parallel()
	r := newWaitRow(t)
	beginRead(t, r.w.World, r.l.Root, "read-dead")
	r.w.Kill(r.l.Root)
	if why := r.why(t); why != "" {
		t.Fatalf("lint-a was not read: %s", why)
	}
	if open := openRuns(t, r.w.World, r.l.Root); len(open) != 0 {
		t.Errorf("open runs %v, want none", open)
	}
}

// TestACheckWaitsForWhatEnds: each row is another run in the way that ends
// inside the bound, and the check reads the tool.
func TestACheckWaitsForWhatEnds(t *testing.T) {
	t.Parallel()
	rows := map[string]func(*testing.T, *waitRow){
		"a live read under the root lock": func(t *testing.T, r *waitRow) {
			t.Helper()
			r.w.HoldLock(r.l.Root, model.RootLock, 1794132000)
			ch := beginRead(t, r.w.World, r.l.Root, "read-other")
			r.before = func(n int) {
				if n == 3 {
					if err := ch.Done(); err != nil {
						t.Error(err)
					}
					r.w.FreeLock(r.l.Root, model.RootLock)
				}
			}
		},
		"a read that began while this one holds the lock": func(t *testing.T, r *waitRow) {
			t.Helper()
			var ch port.FileChange
			r.before = func(n int) {
				switch n {
				case 1:
					ch = beginRead(t, r.w.World, r.l.Root, "read-other")
				case 3:
					if err := ch.Done(); err != nil {
						t.Error(err)
					}
				}
			}
		},
		"a second check between the take and the begin": func(t *testing.T, r *waitRow) {
			t.Helper()
			second := newReads(r)
			r.before = func(n int) {
				if n != 1 {
					return
				}
				a := r.a
				a.Plugins.Reads = second
				// The world's clock stands still, and a run is named by it.
				a.Plugins.Clock = later{a.Plugins.Clock}
				got, err := checkIn(t, r.w, r.l, a)
				if err != nil {
					t.Fatal(err)
				}
				if row, ok := rowOf(got, "lint-a"); ok {
					t.Errorf("the second check did not read lint-a: %s", row.Msg)
				}
			}
		},
		"a take that refuses": func(_ *testing.T, r *waitRow) {
			r.a.Plugins.Reads.Lock = refusingLock{r.a.Plugins.Reads.Lock}
		},
		"a lock this process holds": func(t *testing.T, r *waitRow) {
			t.Helper()
			if _, err := r.w.Ports().Lock.Take(t.Context(), r.l.Root, model.RootLock); err != nil {
				t.Fatal(err)
			}
		},
		"a long apply with no open run": func(_ *testing.T, r *waitRow) {
			r.w.HoldLock(r.l.Root, model.RootLock, 1794132000)
		},
	}
	for name, set := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newWaitRow(t)
			set(t, r)
			if why := r.why(t); why != "" {
				t.Fatalf("lint-a was not read: %s", why)
			}
			if open := openRuns(t, r.w.World, r.l.Root); len(open) != 0 {
				t.Errorf("open runs %v, want none", open)
			}
		})
	}
}

func newReads(r *waitRow) *coreapi.Reads {
	reads := coreapi.NewReads(r.w.Ports().Lock)
	reads.Bound, reads.Step = r.a.Plugins.Reads.Bound, r.a.Plugins.Reads.Step
	return reads
}

// TestACheckLeavesWhatItCannotRollBack: each row is a run that stays open, and
// the check says why after its wait, leaving the run and the files as they were.
func TestACheckLeavesWhatItCannotRollBack(t *testing.T) {
	t.Parallel()
	rows := map[string]struct {
		set  func(*testing.T, *waitRow)
		says string
	}{
		"a dead read while another holds the lock": {func(t *testing.T, r *waitRow) {
			t.Helper()
			beginRead(t, r.w.World, r.l.Root, "run-open")
			r.w.Kill(r.l.Root)
			r.w.HoldLock(r.l.Root, model.RootLock, 1794132000)
		}, coreapi.RecoverLine},
		"a live read that holds no lock": {func(t *testing.T, r *waitRow) {
			t.Helper()
			beginRead(t, r.w.World, r.l.Root, "run-open")
		}, "run the command again"},
		"a dead writing run": {func(t *testing.T, r *waitRow) {
			t.Helper()
			extra := extraOf(t, model.RunExtra{Command: "gragas test", Engine: "t", Plan: "sha256:p"})
			ch, err := r.w.Ports().FileJournal.Begin(r.l.Root, "run-open", extra)
			if err != nil {
				t.Fatal(err)
			}
			before := read(t, r.w.World, r.l.Root, "a.json")
			if err := ch.Replace("a.json", []byte("half"), digest.Hex([]byte(before))); err != nil {
				t.Fatal(err)
			}
			r.w.Kill(r.l.Root)
		}, coreapi.RecoverLine},
	}
	for name, row := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newWaitRow(t)
			row.set(t, r)
			before := read(t, r.w.World, r.l.Root, "a.json")
			if why := r.why(t); !strings.Contains(why, row.says) {
				t.Errorf("the reason %q does not say %q", why, row.says)
			}
			if open := openRuns(t, r.w.World, r.l.Root); !slices.Equal(open, []string{"run-open"}) {
				t.Errorf("open runs %v, want run-open left", open)
			}
			if after := read(t, r.w.World, r.l.Root, "a.json"); after != before {
				t.Errorf("a.json = %q, want %q", after, before)
			}
		})
	}
}

// TestTheWaitIsTheCommandsAndNotEachReads: once the bound is used up, a later
// read of the same command tries once, and the notice was said once.
func TestTheWaitIsTheCommandsAndNotEachReads(t *testing.T) {
	t.Parallel()
	r := newWaitRow(t)
	beginRead(t, r.w.World, r.l.Root, "run-open")
	if r.why(t) == "" {
		t.Fatal("lint-a was read beside a live read")
	}
	first := r.begins
	if r.why(t) == "" {
		t.Fatal("lint-a was read beside a live read")
	}
	if first < 2 || r.begins != first+1 || r.notices != 1 {
		t.Errorf("%d tries, then %d, and %d notices; want several, then one, and one notice", first, r.begins-first, r.notices)
	}
}

// TestAReadingCommandPassesOverARunOfARead: validate reads a root whose one
// open run is a read's, dead or live.
func TestAReadingCommandPassesOverARunOfARead(t *testing.T) {
	t.Parallel()
	for _, dead := range []bool{false, true} {
		j := newJournalWorld(t, goodTables(t))
		j.w.SeedSchemas(validateSchemas()...)
		j.w.ReadTables(coreapi.LoadQueries())
		j.ports = j.w.Ports()
		beginRead(t, j.w, j.root, "read-other")
		if dead {
			j.w.Kill(j.root)
		}
		if _, err := coreapi.Validate(t.Context(), j.ports, j.root, ""); err != nil {
			t.Errorf("dead %v: %v", dead, err)
		}
	}
}

// TestARewriteOverARunOfAReadEndsAsAnOpenRecord: validate --apply meets the run
// its reading let pass: a dead one is recovered first, a live one waited for.
func TestARewriteOverARunOfAReadEndsAsAnOpenRecord(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		dead bool
		word model.Word
		next string
	}{"dead": {true, model.NotReady, coreapi.RecoverLine}, "live": {false, model.Busy, coreapi.WaitLine}} {
		j := newJournalWorld(t, map[string]string{"a.txt": "x"})
		beginRead(t, j.w, j.root, "run-open")
		if row.dead {
			j.w.Kill(j.root)
		}
		plan := model.TableRewrite{Writes: []model.RuleWrite{{Path: "a.txt", Data: []byte("y"), Before: digestOf(t, j.w, j.root, "a.txt")}}, Lines: 1}
		err := coreapi.ApplyTableRewrite(t.Context(), j.ports, j.root, plan)
		if !coreapi.IsOpenRecord(err) || coreapi.OpenWord(err) != row.word || coreapi.OpenNext(err) != row.next {
			t.Errorf("%s: %v", name, err)
		}
		if got := read(t, j.w, j.root, "a.txt"); got != "x" {
			t.Errorf("%s: a.txt = %q, want it unchanged", name, got)
		}
	}
}

// TestProveApplyOverAReadsRun: with a tested set that names tools no version is
// asked, so the apply settles the run itself before it runs a case.
func TestProveApplyOverAReadsRun(t *testing.T) {
	t.Parallel()
	for name, dead := range map[string]bool{"dead": true, "live": false} {
		pw := newProveWorldOf(t, proveBookValue(), nil)
		beginRead(t, pw.w, pw.root, "run-open")
		if dead {
			pw.w.Kill(pw.root)
		}
		got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
		switch {
		case dead && (err != nil || got.Word != model.Done || !got.Wrote):
			t.Errorf("dead: %+v, %v, want done with the grid written", got, err)
		case !dead && (!coreapi.IsOpenRecord(err) || pw.steps.bound != 0):
			t.Errorf("%s: %v, %d step runners bound, want an open record and no case run", name, err, pw.steps.bound)
		}
	}
}

// TestProveApplyAndCacheClearWaitForTheRootLock: a lock put back inside the
// bound ends each done, and one kept ends each busy.
func TestProveApplyAndCacheClearWaitForTheRootLock(t *testing.T) {
	t.Parallel()
	for name, freed := range map[string]bool{"put back": true, "kept": false} {
		want := model.Busy
		if freed {
			want = model.Done
		}
		waiting := func(w *porttest.World, root model.Root) *coreapi.Reads {
			reads := coreapi.NewReads(w.Ports().Lock)
			reads.Bound = 40 * time.Millisecond
			reads.Waiting = func() {
				if freed {
					w.FreeLock(root, model.RootLock)
				}
			}
			w.HoldLock(root, model.RootLock, 1794132000)
			return reads
		}

		pw := newProveWorldOf(t, proveBookValue(), nil)
		ask := proveAsk(pw.root, true)
		ask.Reads = waiting(pw.w, pw.root)
		proved, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if err != nil || proved.Word != want {
			t.Errorf("%s: prove = %q, %v, want %q", name, proved.Word, err, want)
		}

		j := clearWorld(t)
		cleared, err := coreapi.CacheClear(t.Context(), j.ports, j.root, keepAge, waiting(j.w, j.root))
		if err != nil || cleared.Word != want {
			t.Errorf("%s: cache clear = %q, %v, want %q", name, cleared.Word, err, want)
		}
	}
}

// TestAProveDryRunWaitsForARead: with a tested set that names no tool a dry run
// asks each version under a read run, and waits for another read's.
func TestAProveDryRunWaitsForARead(t *testing.T) {
	t.Parallel()
	pw := newProveWorldOf(t, proveBookValue(testedAs()), nil)
	other := beginRead(t, pw.w, pw.root, "read-other")
	pw.w.HoldLock(pw.root, model.RootLock, 1794132000)
	reads := coreapi.NewReads(pw.w.Ports().Lock)
	reads.Bound, reads.Step = 40*time.Millisecond, time.Millisecond
	waited := false
	reads.Waiting = func() {
		waited = true
		if err := other.Done(); err != nil {
			t.Error(err)
		}
		pw.w.FreeLock(pw.root, model.RootLock)
	}
	ask := proveAsk(pw.root, false)
	ask.Reads = reads
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil || got.Word != model.Done || !waited {
		t.Errorf("got %q, %v, waited %v, want done after a wait", got.Word, err, waited)
	}
}

// oneFile is assets with one file under each folder asked for.
type oneFile struct{ port.Assets }

func (oneFile) List(dir string) ([]string, error) { return []string{dir + "/a.json"}, nil }

func (oneFile) Read(string) ([]byte, error) { return []byte("{}\n"), nil }

// freedOnWait is a lock another process puts back once it is waited for.
type freedOnWait struct {
	port.Lock
	free func()
}

func (f freedOnWait) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	f.free()
	return f.Lock.Wait(ctx, root, which)
}

// TestTheContractFixtureWaitsForARead: a folder a check reads in is not busy at
// once.
func TestTheContractFixtureWaitsForARead(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	root := w.Seed("/out", map[string]string{"x": "y"})
	w.HoldLock(root, model.RootLock, 1794132000)
	p := w.Ports()
	p.Assets = oneFile{p.Assets}
	p.Lock = freedOnWait{p.Lock, func() { w.FreeLock(root, model.RootLock) }}
	if _, err := coreapi.ContractFixture(t.Context(), p, model.FixtureRequest{Out: "/out", Apply: true, Here: w.Seed("/here", nil), Run: "run-1"}); err != nil {
		t.Error(err)
	}
}

// unrecovered is a journal whose Recover fails.
type unrecovered struct{ port.FileJournal }

func (unrecovered) Recover(model.Root) error { return errors.New("the record cannot be written") }

// TestARunThatCannotBeRolledBackIsNotWaitedFor: a dead read's run that no try
// can roll back ends the read at its first Begin.
func TestARunThatCannotBeRolledBackIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	rows := map[string]func(*waitRow){
		"a roll-back that fails": func(r *waitRow) {
			r.a.Plugins.FileJournal = unrecovered{r.a.Plugins.FileJournal}
		},
		"a take that refuses": func(r *waitRow) {
			r.a.Plugins.Reads.Lock = refusingLock{r.a.Plugins.Reads.Lock}
		},
	}
	for name, set := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newWaitRow(t)
			set(r)
			beginRead(t, r.w.World, r.l.Root, "read-dead")
			r.w.Kill(r.l.Root)
			if why := r.why(t); why == "" || r.begins != 1 || r.notices != 0 {
				t.Errorf("why %q after %d begins and %d notices, want one begin and a reason", why, r.begins, r.notices)
			}
		})
	}
}

// TestTwoChecksOfThreeReadsBothRead: a second check comes before the run of
// the first one's reads begins, and both read every tool.
func TestTwoChecksOfThreeReadsBothRead(t *testing.T) {
	t.Parallel()
	tools := []string{"lint-a", "lint-b", "lint-c"}
	w, l, a := toolsRecordWorld(t, "", map[string]string{}, tools...)
	read := func(a coreapi.ProjectAsk) {
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Error(err)
			return
		}
		for _, tool := range tools {
			if row, ok := rowOf(got, tool); ok {
				t.Errorf("%s was not read: %s", tool, row.Msg)
			}
		}
	}
	other := a
	// The world's clock stands still, and a run is named by it.
	other.Plugins.Clock = later{a.Plugins.Clock}
	other.Plugins.Reads = coreapi.NewReads(w.Ports().Lock)
	n := 0
	a.Plugins.Reads = coreapi.NewReads(w.Ports().Lock)
	a.Plugins.FileJournal = begins{FileJournal: a.Plugins.FileJournal, n: &n, before: func(int) {
		other.Plugins.Clock = later{other.Plugins.Clock}
		read(other)
	}}
	read(a)
	if n != 1 {
		t.Errorf("%d begins, want one for the check", n)
	}
	if open := openRuns(t, w.World, l.Root); len(open) != 0 {
		t.Errorf("open runs %v, want none", open)
	}
}
