package apply_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A refusal changes nothing (ruling 11): each test below seeds a done run
// first, so that "unchanged" is shown against a journal that is not empty,
// takes the runs before and after and compares them deeply, and wants no
// write, and no Begin, Recover or Forget in the calls (f.wantUntouched).

// TestABusyRootIsRefusedAndTheJournalIsLeftUnchanged: a root with an open run
// whose lock another process holds is busy. The check names the holder's
// run, writes nothing and begins nothing. Risk: a check that records its own
// refusal in the journal of a root another run is writing now.
func TestABusyRootIsRefusedAndTheJournalIsLeftUnchanged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.earlier()
	f.interrupt("run-2", 1, f.threeFiles().spec())
	before := f.quiet()
	f.w.HoldLock(f.root, model.RootLock, instant().Unix())

	o, ok := apply.Ready(t.Context(), f.p, f.root, apply.Check{Run: "run-9", Command: "gragas status", Recover: recoverLine})

	if ok || o.Word != model.Busy || o.Refusal == nil || !strings.Contains(o.Refusal.Observed(), "run-2") {
		t.Fatalf("ready %v, ended %q %+v, want busy naming run-2", ok, o.Word, o.Refusal)
	}
	f.wantUntouched(before)
	if len(before) != 2 {
		t.Errorf("the journal held %d runs, want the earlier one and the open one", len(before))
	}
}

// TestARootWithAnOpenRunIsNotReadyAndTheJournalIsLeftUnchanged: an open run
// whose lock is free is not ready. The check names the run and its recovery
// line, puts the lock back, writes nothing and begins nothing. Risk: a check
// that recovers, or records its refusal, when it only reads.
func TestARootWithAnOpenRunIsNotReadyAndTheJournalIsLeftUnchanged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.earlier()
	f.interrupt("run-2", 1, f.threeFiles().spec())
	before := f.quiet()

	o, ok := apply.Ready(t.Context(), f.p, f.root, apply.Check{Run: "run-9", Command: "gragas status", Recover: recoverLine})

	if ok || o.Word != model.NotReady || o.Refusal == nil || !strings.Contains(o.Refusal.Observed(), "run-2") || o.Refusal.Hint() != recoverLine {
		t.Fatalf("ready %v, ended %q %+v, want not ready naming run-2", ok, o.Word, o.Refusal)
	}
	f.wantUntouched(before)
	if open := f.open(); !slices.Equal(open, []string{"run-2"}) {
		t.Errorf("open runs %v, want run-2 left for the recovery", open)
	}
	if h, err := f.inner().Lock.Take(t.Context(), f.root, model.RootLock); err != nil {
		t.Errorf("the lock was not put back: %v", err)
	} else if err := f.inner().Lock.Release(h); err != nil {
		t.Fatal(err)
	}
}

// TestAPlanThatIsNotTheOneAgreedToIsRefusedAndTheJournalIsLeftUnchanged: a
// yes names a plan digest the sealed plan does not have. The run ends refused
// as moved, with the plan it found, begins nothing and writes nothing. Risk:
// a plan a person did not see applied on their yes (A44), or a refusal that
// leaves a run behind.
func TestAPlanThatIsNotTheOneAgreedToIsRefusedAndTheJournalIsLeftUnchanged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.earlier()
	tp := f.yesPlan()
	before := f.quiet()
	s := tp.spec()
	s.Agreed = model.Digest("sha256:" + strings.Repeat("0", 64))

	o := f.run(s)

	if o.Word != model.Refused || !o.Moved || o.Refusal == nil || o.Plan.Digest == "" || o.Plan.Digest == s.Agreed {
		t.Fatalf("ended %q, moved %v, plan %q (refusal %+v), want refused, moved, with the plan it found", o.Word, o.Moved, o.Plan.Digest, o.Refusal)
	}
	f.wantUntouched(before)
}

// TestAPathThatLeavesTheRootIsRefusedAndTheJournalIsLeftUnchanged (B11): a
// read of an input, of a target, or of a file a line is added to, that the
// tree answers with port.ErrOutside, ends refused naming the path, begins
// nothing and writes nothing. Risk: a path that leaves the root no longer a
// refusal, or one that is refused only after the run began.
func TestAPathThatLeavesTheRootIsRefusedAndTheJournalIsLeftUnchanged(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		path string
		spec func(f *fixture) apply.Spec
	}{
		{"an input", "rules/a.yaml", func(f *fixture) apply.Spec {
			return rawSpec(f, []model.Input{{Path: "rules/a.yaml", Digest: activeA()}},
				model.Target{Path: "rules/b.yaml", Before: activeA(), Data: []byte("x")})
		}},
		{"a target", "rules/a.yaml", func(f *fixture) apply.Spec {
			return rawSpec(f, nil, model.Target{Path: "rules/a.yaml", Before: activeA(), Data: []byte("status: retired\n")})
		}},
		{"a file a line is added to", "history.jsonl", func(f *fixture) apply.Spec {
			return rawSpec(f, nil, model.Target{Path: "history.jsonl", Data: []byte(`{"n":2}`), Append: true})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.earlier()
			s := tc.spec(f)
			before := f.quiet()
			f.p.Tree = errTree{f.p.Tree, tc.path, port.ErrOutside}

			o := f.run(s)

			if o.Word != model.Refused || o.Refusal == nil || !strings.Contains(o.Refusal.Observed(), tc.path+" leaves the root") {
				t.Fatalf("ended %q %+v, want refused saying %s leaves the root", o.Word, o.Refusal, tc.path)
			}
			f.wantUntouched(before)
			wantNoEffect(t, f)
		})
	}
}
