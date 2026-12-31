package apply_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestTwoDataFilesAndARecordAreWrittenDataFirstRecordLast: the calls of one
// run, in order, from the lock to its release. Every digest is read before
// the run begins, so a refusal writes nothing, the run is begun before the
// first write, each file is read back after its write, the record of the yes
// is the last file, and every file is read again for the goal before the
// run is ended. Risk: a write path that reorders these, which is the
// crash-safety it exists for.
func TestTwoDataFilesAndARecordAreWrittenDataFirstRecordLast(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}, edit{path: "rules/b.yaml", data: "status: trial\n"})
	tp.yes, tp.inputs = true, []string{"identity.yaml"}

	o := f.run(tp.spec())

	wantDone(t, o)
	want := []string{
		"take root",
		"read identity.yaml", "read rules/a.yaml", "read rules/b.yaml", "read history.jsonl",
		"begin " + runID,
		"replace rules/a.yaml", "read rules/a.yaml",
		"replace rules/b.yaml", "read rules/b.yaml",
		"append history.jsonl", "read history.jsonl",
		"read rules/a.yaml", "read rules/b.yaml", "read history.jsonl",
		"done",
		"release root",
	}
	if !slices.Equal(f.spy.log, want) {
		t.Errorf("calls:\n got %q\nwant %q", f.spy.log, want)
	}
	if got := f.content("rules/a.yaml") + f.content("rules/b.yaml"); got != "status: retired\nstatus: trial\n" {
		t.Errorf("data files hold %q", got)
	}
	if !slices.Equal(o.Changes, []string{"rules/a.yaml", "rules/b.yaml", "history.jsonl"}) {
		t.Errorf("changes %q", o.Changes)
	}
}

// TestTheJournalKeepsEachOldFileAndClosesWithItsDigests: the run ends done and
// its extra names the command, the engine and the digest of the plan the run
// applied; each file it touched is kept with the digest of its old bytes and
// of the bytes it left. Risk: a kept digest of the new bytes, or a yes with
// another plan's digest (cli.commands.25).
func TestTheJournalKeepsEachOldFileAndClosesWithItsDigests(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"})
	tp.yes = true

	o := f.run(tp.spec())

	wantDone(t, o)
	if o.Plan.Digest == "" || o.Plan.Yes == nil || o.Plan.Yes.Plan != o.Plan.Digest {
		t.Fatalf("the sealed plan %+v does not carry its digest in its yes", o.Plan)
	}
	lines := strings.Split(strings.TrimSuffix(f.content("history.jsonl"), "\n"), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], string(o.Plan.Digest)) {
		t.Errorf("history.jsonl = %q, want the old line then a yes naming %s", lines, o.Plan.Digest)
	}
	runs := f.runs()
	if len(runs) != 1 {
		t.Fatalf("the journal holds %d runs, want the one", len(runs))
	}
	run := runs[0]
	if run.ID != runID || run.Outcome != model.RunDone {
		t.Errorf("run %q ended %q, want %q done", run.ID, run.Outcome, runID)
	}
	if e := apply.ExtraOf(run); e.Command != "gragas test --apply" || e.Engine != "v0.0.0-test" || e.Plan != string(o.Plan.Digest) || e.Word != "" || len(e.Recovered) != 0 {
		t.Errorf("the run's extra is %+v, want the command, the engine and the plan digest alone", e)
	}
	want := []model.FileKept{
		{Path: "rules/a.yaml", Existed: true, Before: hex("status: active\n"), After: hex("status: retired\n")},
		{Path: "history.jsonl", Existed: true, Before: hex(`{"n":1}` + "\n"), After: hex(f.content("history.jsonl"))},
	}
	if len(run.Kept) != len(want) {
		t.Fatalf("the run kept %+v, want the two files", run.Kept)
	}
	for i, k := range run.Kept {
		k.At = ""
		if k != want[i] {
			t.Errorf("kept %d is %+v, want %+v", i, k, want[i])
		}
	}
}

// TestATreeThatMovedBetweenPlanAndLockIsRefusedBeforeTheFirstWrite: the plan
// read a file, the tree changed, and the run ends refused naming that file.
// A target that moved is refused the same way. The journal already holds a
// run, and the refusal leaves its runs as they were, begins nothing and
// writes nothing: the check comes before Begin. Risk: writing a result made
// from stale inputs (cli.commands.22, A44), or a refusal that leaves a run
// in the journal.
func TestATreeThatMovedBetweenPlanAndLockIsRefusedBeforeTheFirstWrite(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		moved string
	}{
		{"an input the plan only read", "identity.yaml"},
		{"a target the plan writes", "rules/a.yaml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			before := f.earlier()
			tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}, edit{path: "rules/b.yaml", data: "status: trial\n"})
			tp.inputs = []string{"identity.yaml"}
			tp.moved = func() {
				cur, _ := f.w.File(f.root, tc.moved)
				f.drift(tc.moved, cur+"# edited by hand\n")
			}

			o := f.run(tp.spec())

			if o.Word != model.Refused || o.Refusal == nil || !strings.Contains(o.Refusal.Observed(), tc.moved) {
				t.Fatalf("ended %q %+v, want refused naming %s", o.Word, o.Refusal, tc.moved)
			}
			f.wantUntouched(before)
			if tail := f.spy.log[len(f.spy.log)-1]; tail != "release root" {
				t.Errorf("last call %q: the lock was not put back", tail)
			}
		})
	}
}

// drift is the tree moving under a run with no write of the port's: the file
// at p now holds data, and the rest is as it was.
func (f *fixture) drift(p, data string) {
	files := map[string]string{}
	for _, q := range fixturePaths() {
		if c, ok := f.w.File(f.root, q); ok {
			files[q] = c
		}
	}
	files[p] = data
	f.w.Seed(string(f.root), files)
}

// TestAHeldLockEndsBusyWithTheHoldersTime: another process holds the root
// lock since a time; the run ends busy, says when, and calls nothing else.
// Risk: a second writer on one root (cli.commands.3, store.consistency.1).
func TestAHeldLockEndsBusyWithTheHoldersTime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	before := f.earlier()
	f.w.HoldLock(f.root, model.RootLock, 1794132000)
	tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"})

	o := f.run(tp.spec())

	if o.Word != model.Busy || o.Refusal == nil || !strings.Contains(o.Refusal.Observed(), "1794132000") {
		t.Fatalf("ended %q %+v, want busy naming the holder's time", o.Word, o.Refusal)
	}
	if o.Refusal.Hint() == "" {
		t.Error("a busy refusal carries the line to type")
	}
	f.wantUntouched(before)
	if !slices.Equal(f.spy.log, []string{"take root"}) {
		t.Errorf("calls %q, want the lock alone", f.spy.log)
	}
}

// TestASecondRunWithTheSameInputsIsDoneNothingToDo: a plan whose goal already
// holds is the empty delta. The table is the model's idempotent shape: retire
// a retired rule, waive a waived path, bind an existing binding. Risk: a
// second run that writes again or journals (cli.commands.2, cli.commands.6).
func TestASecondRunWithTheSameInputsIsDoneNothingToDo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		edit edit
	}{
		{"retire a retired rule", edit{path: "rules/a.yaml", data: "status: retired\n"}},
		{"waive a waived path", edit{path: "state/waive.yaml", data: "waivers: [src/gen]\n"}},
		{"bind an existing binding", edit{path: "rules/b.yaml", data: "bindings: [lint.x]\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tp := f.plan(tc.edit)

			first := f.run(tp.spec())
			wantDone(t, first)
			if first.Nothing || len(first.Changes) != 1 {
				t.Fatalf("the first run %+v, want one change", first)
			}
			writes, runs, calls := len(f.w.Writes), len(f.runs()), len(f.spy.log)

			again := tp.spec()
			again.Run = "run-2"
			second := f.run(again)

			wantDone(t, second)
			if !second.Nothing || len(second.Changes) != 0 {
				t.Errorf("the second run %+v, want done, nothing to do", second)
			}
			if len(f.w.Writes) != writes || len(f.runs()) != runs {
				t.Errorf("the second run wrote %d times and began %d runs", len(f.w.Writes)-writes, len(f.runs())-runs)
			}
			if got, want := f.spy.log[calls:], []string{"take root", "release root"}; !slices.Equal(got, want) {
				t.Errorf("the second run called %q, want only the lock", got)
			}
		})
	}
}

// TestAConfirmThatDoesNotNameTheThingIsRefusedBeforeTheLock: a destructive
// command takes the name it removes. A wrong, an empty and a case-folded name
// each end refused with nothing taken; the right one runs. Risk: a withdraw
// or an archive run by a flag that was not read (cli.commands.3).
func TestAConfirmThatDoesNotNameTheThingIsRefusedBeforeTheLock(t *testing.T) {
	t.Parallel()
	for _, given := range []string{"", "other", "V1.0.0", "v1.0.0 "} {
		f := newFixture(t)
		s := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec()
		s.Name, s.Confirmed, s.Line = "v1.0.0", given, fakeLine

		o := f.run(s)

		if o.Word != model.Refused || o.Refusal == nil || !slices.Equal(o.Refusal.Valid(), []string{"v1.0.0"}) ||
			!strings.Contains(o.Refusal.Hint(), "|--confirm|v1.0.0]") {
			t.Errorf("confirm %q ended %q %+v, want refused with the name and the line to type", given, o.Word, o.Refusal)
		}
		if len(f.spy.log) != 0 || len(f.w.Writes) != 0 {
			t.Errorf("confirm %q: called %q and wrote %v", given, f.spy.log, f.w.Writes)
		}
	}
	f := newFixture(t)
	s := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec()
	s.Name, s.Confirmed = "v1.0.0", "v1.0.0"
	wantDone(t, f.run(s))
}

// TestTheScopeOfARunIsWhatScopeFromGives: a command whose scope is read when the
// plan is made is held to what is read then, and to no pattern of Scope. Risk: a
// scope that comes late is no scope, and a run writes where nothing named the file.
func TestTheScopeOfARunIsWhatScopeFromGives(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		from []string
		want model.Word
	}{
		{"none", nil, model.Refused},
		{"another file", []string{"identity.yaml"}, model.Refused},
		{"the file", []string{"rules/new.yaml"}, model.Done},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			s := f.plan().spec()
			s.Scope = []string{"rules/*"}
			s.ScopeFrom = func() []string { return tc.from }
			s.Render = func(model.Delta) ([]model.Target, error) {
				return []model.Target{{Path: "rules/new.yaml", Data: []byte("x")}}, nil
			}
			s.Plan = func(context.Context) (model.Plan, error) {
				return model.Plan{Delta: model.Delta{Changes: []model.Change{{Entity: "file:rules/new.yaml"}}}}, nil
			}

			o := f.run(s)

			if o.Word != tc.want {
				t.Fatalf("ended %q, want %q", o.Word, tc.want)
			}
			if tc.want == model.Refused && (len(f.w.Writes) != 0 || len(f.runs()) != 0) {
				t.Error("a refused run wrote or left a run")
			}
		})
	}
}

// TestAPathOutsideTheScopeOrNotCleanIsRefusedBeforeTheIntent: every target is
// vetted before anything is journalled. Risk: a plan that writes where the
// command did not say, or into the repository's own folder, which runs hooks
// (cli.commands.4).
func TestAPathOutsideTheScopeOrNotCleanIsRefusedBeforeTheIntent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, path string }{
		{"outside the scope", "identity.yaml"},
		{"climbing", "../rules/a.yaml"},
		{"climbing inside", "rules/../rules/a.yaml"},
		{"absolute", "/work/scratch/hosts"},
		{"a backslash", backslashed(t)["file"]},
		{"the repository's folder", ".git/hooks/pre-push"},
		{"the repository's folder, folded", ".GIT/config"},
		{"the repository's folder, padded", ".git /config"},
		{"empty", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			s := f.plan().spec()
			if tc.name != "outside the scope" {
				s.Scope = []string{"*", "*/*", "*/*/*", ".git/*", ".GIT/*", ".git /*", "../rules/*", "/work/scratch/*", "rules/../rules/*", backslashed(t)["scope"]}
			}
			s.Render = func(model.Delta) ([]model.Target, error) {
				return []model.Target{{Path: tc.path, Data: []byte("x")}}, nil
			}
			s.Plan = func(context.Context) (model.Plan, error) {
				return model.Plan{Delta: model.Delta{Changes: []model.Change{{Entity: "file:" + tc.path}}}}, nil
			}

			o := f.run(s)

			if o.Word != model.Refused {
				t.Fatalf("ended %q, want refused", o.Word)
			}
			if len(f.w.Writes) != 0 || len(f.runs()) != 0 {
				t.Errorf("wrote %v and began %d runs", f.w.Writes, len(f.runs()))
			}
		})
	}
	f := newFixture(t)
	s := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec()
	s.Scope = nil
	if o := f.run(s); o.Word != model.Refused {
		t.Errorf("a command with no scope ended %q, want refused", o.Word)
	}
}

// TestAPlanThatWritesAFileTwiceOrAddsALineWithANewlineIsRefused: a file is
// written once per run, and an appended line is one line. Risk: a second
// write that the journal keeps as the original, or two lines under one
// record.
func TestAPlanThatWritesAFileTwiceOrAddsALineWithANewlineIsRefused(t *testing.T) {
	t.Parallel()
	for name, targets := range map[string][]model.Target{
		"twice":   {{Path: "rules/a.yaml", Before: apply.DigestBytes([]byte("status: active\n")), Data: []byte("a")}, {Path: "rules/a.yaml", Before: apply.DigestBytes([]byte("status: active\n")), Data: []byte("b")}},
		"newline": {{Path: "history.jsonl", Before: apply.DigestBytes([]byte("{\"n\":1}\n")), Data: []byte("one\ntwo"), Append: true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			s := f.plan().spec()
			s.Render = func(model.Delta) ([]model.Target, error) { return targets, nil }
			s.Plan = func(context.Context) (model.Plan, error) {
				return model.Plan{Delta: model.Delta{Changes: []model.Change{{Entity: "x"}}}}, nil
			}
			if o := f.run(s); o.Word != model.Refused || len(f.w.Writes) != 0 {
				t.Errorf("ended %q after %v", o.Word, f.w.Writes)
			}
		})
	}
}

// TestALockIsPutBackOnEveryPath: after done, nothing to do, refused, busy
// excepted, a failed plan, a failed write and a cancelled run, the next Take
// of the root lock succeeds. Risk: a lock left held, which blocks every later
// writer (go.concurrency.3).
func TestALockIsPutBackOnEveryPath(t *testing.T) {
	t.Parallel()
	edits := []edit{{path: "rules/a.yaml", data: "status: retired\n"}}
	for name, arrange := range map[string]func(f *fixture, s *apply.Spec) context.Context{
		"done":    func(*fixture, *apply.Spec) context.Context { return t.Context() },
		"nothing": func(f *fixture, s *apply.Spec) context.Context { *s = f.plan().spec(); return t.Context() },
		"plan failed": func(_ *fixture, s *apply.Spec) context.Context {
			s.Plan = func(context.Context) (model.Plan, error) { return model.Plan{}, errBoom }
			return t.Context()
		},
		"write failed": func(f *fixture, _ *apply.Spec) context.Context {
			f.w.WriteFails("rules/a.yaml", errBoom)
			return t.Context()
		},
		"cancelled": func(*fixture, *apply.Spec) context.Context {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			return ctx
		},
		"moved": func(f *fixture, s *apply.Spec) context.Context {
			tp := f.plan(edits...)
			tp.moved = func() { f.w.Seed(string(f.root), map[string]string{"rules/a.yaml": "other\n"}) }
			*s = tp.spec()
			return t.Context()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			s := f.plan(edits...).spec()
			ctx := arrange(f, &s)
			apply.Run(ctx, f.p, f.root, s)
			h, err := f.inner().Lock.Take(t.Context(), f.root, model.RootLock)
			if err != nil {
				t.Fatalf("the lock is still held: %v", err)
			}
			_ = f.inner().Lock.Release(h)
		})
	}
}

// TestAFailedReleaseOfTheLockEndsFailed: a lock that cannot be put back is not
// hidden behind done.
func TestAFailedReleaseOfTheLockEndsFailed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.p.Lock = badRelease{f.p.Lock}
	o := f.run(f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec())
	if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailLock || o.Failure.Run() != runID {
		t.Errorf("ended %q %+v, want failed, kind lock, the run id", o.Word, o.Failure)
	}
}

type badRelease struct{ port.Lock }

func (badRelease) Release(model.Hold) error { return errBoom }

// TestAJournalThatCannotBeWrittenStopsTheEffect: a journal that fails to
// Begin, or to end the run done, ends the run failed, kind journal, before
// the first write or with every write put back. A roll-back that fails too
// leaves the run open, and the cause says so. Risk: an effect with no run
// to roll it back (store.consistency.4).
func TestAJournalThatCannotBeWrittenStopsTheEffect(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		arrange func(f *fixture)
		// writes is how many writes the world saw, a roll-back's too.
		writes int
		// outcome is how the journal holds the run, "-" when it holds none.
		outcome    string
		rolledBack bool
	}{
		{"the begin", func(f *fixture) {
			f.p.FileJournal = hookJournal{FileJournal: f.p.FileJournal, begin: errBoom}
		}, 0, "-", false},
		// The write, then its roll-back: the tree is put back and the run ends
		// rolled back.
		{"the end", func(f *fixture) {
			f.hook(hookChange{done: func(func() error) error { return errBoom }})
		}, 2, model.RunRolledBack, true},
		// The end fails and so does the roll-back: the run stays open for the
		// next command.
		{"the end and the roll-back", func(f *fixture) {
			f.hook(hookChange{
				done:     func(func() error) error { return errBoom },
				rollBack: func(func() error) error { return errBoom },
			})
		}, 1, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tc.arrange(f)

			o := f.run(f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec())

			if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailJournal || o.Failure.Run() != runID {
				t.Fatalf("ended %q %+v, want failed, kind journal, with the run id", o.Word, o.Failure)
			}
			if len(f.w.Writes) != tc.writes {
				t.Errorf("wrote %d files, want %d", len(f.w.Writes), tc.writes)
			}
			if o.RolledBack != tc.rolledBack {
				t.Errorf("rolled back %v, want %v", o.RolledBack, tc.rolledBack)
			}
			runs := f.runs()
			switch {
			case tc.outcome == "-" && len(runs) != 0:
				t.Errorf("the journal holds %+v, want no run", runs)
			case tc.outcome != "-" && (len(runs) != 1 || runs[0].Outcome != tc.outcome):
				t.Errorf("the journal holds %+v, want one run with the outcome %q", runs, tc.outcome)
			}
		})
	}
}

// TestAFailedWriteEndsFailedWithTheRunIdAndRollsBack: the second of three
// writes fails. The run is failed with its id and rolled back: the first file
// is put back, the second, never written, is left as it is, the third was
// never touched, and the run ends rolled back, keeping only the file it
// wrote (cli.commands.7).
func TestAFailedWriteEndsFailedWithTheRunIdAndRollsBack(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.w.WriteFails("rules/b.yaml", errBoom)
	tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}, edit{path: "rules/b.yaml", data: "status: trial\n"})
	tp.yes = true

	o := f.run(tp.spec())

	if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailWrite || o.Failure.Run() != runID || !errors.Is(o.Cause, errBoom) {
		t.Fatalf("ended %q %+v cause %v, want failed, kind write, the run id", o.Word, o.Failure, o.Cause)
	}
	run := f.runOf(runID)
	if run.Outcome != model.RunRolledBack {
		t.Errorf("the run ended %q, want rolled back", run.Outcome)
	}
	if len(run.Kept) != 1 || run.Kept[0].Path != "rules/a.yaml" || !run.Kept[0].Existed || run.Kept[0].Before != hex("status: active\n") {
		t.Errorf("the run kept %+v, want rules/a.yaml as it was", run.Kept)
	}
	if !o.RolledBack {
		t.Error("the run does not say it was rolled back")
	}
	if f.content("rules/a.yaml") != "status: active\n" || f.content("rules/b.yaml") != "status: active\n" || f.content("history.jsonl") != "{\"n\":1}\n" {
		t.Errorf("tree: a=%q b=%q history=%q", f.content("rules/a.yaml"), f.content("rules/b.yaml"), f.content("history.jsonl"))
	}
	if open := f.open(); len(open) != 0 {
		t.Errorf("open runs %v remain", open)
	}
}

// TestAFileThatDoesNotHoldWhatWasWrittenEndsFailed: the read back after a
// write is compared with the bytes written (cli.commands.22). A tree that
// reads wrong over a file the run did write is failed, kind verify, and
// rolled back. A file that holds bytes the run never wrote is not rolled
// back over: the run ends failed, kind verify, with its run open, naming
// the file. Risk: a write that returned nil and left something else, and a
// roll-back over bytes that are not the run's.
func TestAFileThatDoesNotHoldWhatWasWrittenEndsFailed(t *testing.T) {
	t.Parallel()
	t.Run("a read that lies", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.p.Tree = lyingTree{Tree: f.p.Tree, path: "rules/a.yaml"}
		o := f.run(f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec())
		if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailVerify {
			t.Errorf("ended %q %+v, want failed, kind verify", o.Word, o.Failure)
		}
		if run := f.runOf(runID); run.Outcome != model.RunRolledBack || !o.RolledBack {
			t.Errorf("the run ended %q, rolled back %v; want it rolled back", run.Outcome, o.RolledBack)
		}
		if got := f.content("rules/a.yaml"); got != "status: active\n" {
			t.Errorf("rules/a.yaml holds %q, want it put back", got)
		}
	})
	t.Run("a write that left other bytes", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.hook(hookChange{write: func(_, p string, do func() error) error {
			err := do()
			if err == nil && p == "rules/a.yaml" {
				f.change(p, "other: bytes\n") // another writer, right after
			}
			return err
		}})
		o := f.run(f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec())
		if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailVerify {
			t.Errorf("ended %q %+v, want failed, kind verify", o.Word, o.Failure)
		}
		if o.RolledBack || o.Cause == nil || !strings.Contains(o.Cause.Error(), "rules/a.yaml") || !errors.Is(o.Cause, port.ErrFileChanged) {
			t.Errorf("rolled back %v, cause %v; want the run open, naming a", o.RolledBack, o.Cause)
		}
		if open := f.open(); !slices.Equal(open, []string{runID}) {
			t.Errorf("open runs %v, want %s", open, runID)
		}
		if got := f.content("rules/a.yaml"); got != "other: bytes\n" {
			t.Errorf("rules/a.yaml holds %q, want the other writer's bytes kept", got)
		}
	})
}

// lyingTree reads path as something else once it has been written.
type lyingTree struct {
	port.Tree
	path string
}

func (l lyingTree) Read(r model.Root, p string) ([]byte, error) {
	b, err := l.Tree.Read(r, p)
	if p == l.path && strings.Contains(string(b), "retired") {
		return []byte("something else"), err
	}
	return b, err
}

// TestACancelledRunWritesNothingMore: a context that ends before the first
// write ends the run failed, kind cancelled, and no file is touched.
func TestACancelledRunWritesNothingMore(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	s := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}, edit{path: "rules/b.yaml", data: "status: trial\n"}).spec()
	plan := s.Plan
	s.Plan = func(c context.Context) (model.Plan, error) { p, err := plan(c); cancel(); return p, err }

	o := apply.Run(ctx, f.p, f.root, s)

	if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailCancelled && o.Failure.Kind() != apply.FailPlan {
		t.Fatalf("ended %q %+v", o.Word, o.Failure)
	}
	if len(f.w.Writes) != 0 {
		t.Errorf("wrote %v", f.w.Writes)
	}
}

// TestAppendEndsATornLastLineAndTheRecordHoldsTheYes: a history file whose
// last line has no newline gets the line on a line of its own, and the read
// back accepts it.
func TestAppendEndsATornLastLineAndTheRecordHoldsTheYes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.w.Seed(string(f.root), map[string]string{"rules/a.yaml": "status: active\n", "history.jsonl": `{"n":1}`})
	tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"})
	tp.yes = true

	o := f.run(tp.spec())

	wantDone(t, o)
	lines := strings.Split(strings.TrimSuffix(f.content("history.jsonl"), "\n"), "\n")
	if len(lines) != 2 || lines[0] != `{"n":1}` {
		t.Errorf("history.jsonl = %q", lines)
	}
}

// TestAPlanOrRenderThatFailsEndsFailedBeforeAnyRecord.
func TestAPlanOrRenderThatFailsEndsFailedBeforeAnyRecord(t *testing.T) {
	t.Parallel()
	for name, arrange := range map[string]func(*apply.Spec){
		"plan": func(s *apply.Spec) {
			s.Plan = func(context.Context) (model.Plan, error) { return model.Plan{}, errBoom }
		},
		"render": func(s *apply.Spec) { s.Render = func(model.Delta) ([]model.Target, error) { return nil, errBoom } },
		"record": func(s *apply.Spec) {
			s.Record = func(model.Yes) (model.Target, error) { return model.Target{}, errBoom }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"})
			tp.yes = true
			s := tp.spec()
			arrange(&s)
			o := f.run(s)
			if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailPlan || !errors.Is(o.Cause, errBoom) {
				t.Errorf("ended %q %+v cause %v, want failed, kind plan", o.Word, o.Failure, o.Cause)
			}
			if len(f.runs()) != 0 || len(f.w.Writes) != 0 {
				t.Errorf("began %d runs and wrote %v", len(f.runs()), f.w.Writes)
			}
		})
	}
}

// TestACallThatGivesNoRunIdOrNoFunctionsIsFailedWiring.
func TestACallThatGivesNoRunIdOrNoFunctionsIsFailedWiring(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for name, mutate := range map[string]func(*apply.Spec){
		"no run":    func(s *apply.Spec) { s.Run = "" },
		"no plan":   func(s *apply.Spec) { s.Plan = nil },
		"no render": func(s *apply.Spec) { s.Render = nil },
		"a yes without a record function": func(s *apply.Spec) {
			plan := s.Plan
			s.Plan = func(c context.Context) (model.Plan, error) {
				p, err := plan(c)
				p.Yes = &model.Yes{Who: "x"}
				return p, err
			}
		},
		"a record function without a yes": func(s *apply.Spec) {
			s.Record = func(model.Yes) (model.Target, error) { return model.Target{}, nil }
		},
	} {
		s := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec()
		mutate(&s)
		o := f.run(s)
		if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailWiring || o.Failure.Run() == "" {
			t.Errorf("%s: ended %q %+v, want failed, kind wiring, a run id", name, o.Word, o.Failure)
		}
	}
	if len(f.w.Writes) != 0 {
		t.Errorf("wrote %v", f.w.Writes)
	}
}

// TestARecordThatMovesBetweenItsTwoCallsIsFailedWiring: the record's path is
// fixed before the digest, so a function that answers another path the second
// time is refused rather than written.
func TestARecordThatMovesBetweenItsTwoCallsIsFailedWiring(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tp := f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"})
	tp.yes = true
	s := tp.spec()
	calls := 0
	s.Record = func(y model.Yes) (model.Target, error) {
		calls++
		return model.Target{Path: map[int]string{1: "history.jsonl", 2: "rules/b.yaml"}[calls], Data: []byte("x"), Append: true}, nil
	}
	if o := f.run(s); o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailWiring || len(f.w.Writes) != 0 {
		t.Errorf("ended %q %+v after %v", o.Word, o.Failure, f.w.Writes)
	}
}

// TestADeleteKeepsTheOldFileTakesItAwayThroughTheChangeAndHoldsItsGoal: a plan
// that drops a file has the run keep its old digest, with none after,
// removes it through the change's Remove, and ends done with the file not
// there; the same words again have nothing to do. A file that changed
// between the plan and the lock is refused with nothing removed.
// Risk: a delete that keeps no copy, one that leaves the file, or one that
// removes a file the plan never read.
func TestADeleteKeepsTheOldFileTakesItAwayThroughTheChangeAndHoldsItsGoal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tp := f.plan(edit{path: "rules/b.yaml", drop: true})

	o := f.run(tp.spec())

	wantDone(t, o)
	if got := f.content("rules/b.yaml"); got != "<absent>" {
		t.Errorf("rules/b.yaml holds %q after its delete", got)
	}
	if !slices.Contains(f.spy.log, "remove rules/b.yaml") || slices.Contains(f.spy.log, "replace rules/b.yaml") {
		t.Errorf("calls %q: the file was not taken away through Remove", f.spy.log)
	}
	run := f.runOf(runID)
	if len(run.Kept) != 1 || run.Kept[0].Path != "rules/b.yaml" || !run.Kept[0].Existed ||
		run.Kept[0].Before != hex("status: active\n") || run.Kept[0].After != "" {
		t.Errorf("the run kept %+v, want rules/b.yaml as it was and nothing after", run.Kept)
	}
	next := f.plan(edit{path: "rules/b.yaml", drop: true}).spec()
	next.Run = "run-2"
	if again := f.run(next); again.Word != model.Done || !again.Nothing || len(again.Changes) != 0 {
		t.Errorf("a second delete: %q %+v, want done, nothing to do", again.Word, again)
	}

	moved := newFixture(t)
	mp := moved.plan(edit{path: "rules/b.yaml", drop: true})
	mp.moved = func() {
		moved.drift("rules/b.yaml", "status: active\n# edited by hand\n")
	}
	if r := moved.run(mp.spec()); r.Word != model.Refused || moved.content("rules/b.yaml") == "<absent>" || len(moved.runs()) != 0 {
		t.Errorf("a file edited after the plan: %q, file %q, want refused and kept", r.Word, moved.content("rules/b.yaml"))
	}
}
