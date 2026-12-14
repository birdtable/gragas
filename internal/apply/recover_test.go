package apply_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// threeFiles is a plan that replaces a, makes state/new.yaml, replaces b
// and adds a history line: one file of each kind a roll-back puts back.
func (f *fixture) threeFiles() testPlan {
	tp := f.plan(
		edit{path: "rules/a.yaml", data: "status: retired\n"},
		edit{path: "state/new.yaml", data: "made: yes\n"},
		edit{path: "rules/b.yaml", data: "status: trial\n"},
	)
	tp.yes = true
	return tp
}

// cancelAfter is a write hook that cancels its context once n writes have
// landed: a SIGINT or a SIGTERM arriving mid-write, as signal.NotifyContext
// delivers one.
func cancelAfter(n int, cancel context.CancelFunc) func(string, string, func() error) error {
	left := n
	return func(_, _ string, do func() error) error {
		err := do()
		if left--; left == 0 {
			cancel()
		}
		return err
	}
}

// TestACancelledContextMidWriteRollsEveryFileBackByteForByte: the context
// ends once a is replaced and state/new.yaml made. The run ends failed, kind
// cancelled, with its run id, and rolled back: a holds its old bytes,
// state/new.yaml is gone, b and the history were never touched, and the run
// ends "rolled back" in the journal, by one roll-back call. The control is
// the same plan uncancelled, which ends done. Risk: a cancelled run that
// leaves a half-applied tree (go.concurrency.4, cli.commands.7).
func TestACancelledContextMidWriteRollsEveryFileBackByteForByte(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	before := f.snapshot(fixturePaths()...)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	f.hook(hookChange{write: cancelAfter(2, cancel)})

	o := apply.Run(ctx, f.p, f.root, f.threeFiles().spec())

	if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailCancelled || o.Failure.Run() != runID {
		t.Fatalf("ended %q %+v, want failed, kind cancelled, with the run id", o.Word, o.Failure)
	}
	if !o.RolledBack {
		t.Errorf("the run does not say it was rolled back; cause %v", o.Cause)
	}
	if after := f.snapshot(fixturePaths()...); !maps.Equal(after, before) {
		t.Errorf("the tree after\n %q\nwant it as before\n %q", after, before)
	}
	tail := []string{"rollback", "release root"}
	if log := f.spy.log; len(log) < len(tail) || !slices.Equal(log[len(log)-len(tail):], tail) {
		t.Errorf("the roll-back's calls:\n got %q\nwant them to end %q", log, tail)
	}
	if got := f.runOf(runID).Outcome; got != model.RunRolledBack {
		t.Errorf("the run ended %q, want rolled back", got)
	}
	if open := f.open(); len(open) != 0 {
		t.Errorf("open runs %v remain", open)
	}

	t.Run("the control, uncancelled, ends done", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		wantDone(t, f.run(f.threeFiles().spec()))
		if f.content("state/new.yaml") != "made: yes\n" {
			t.Errorf("state/new.yaml = %q", f.content("state/new.yaml"))
		}
	})
}

// TestAWritingCommandRollsBackAnOpenRecordSaysSoAndGoesOnWithItsOwnPlan:
// run-0 is killed once a is replaced and state/new.yaml made, which leaves
// its run open. The next writing command rolls run-0 back through the
// journal's Recover under its own lock, says so in Recovered and in its own
// extra, then applies its own plan; run-0 ends "rolled back". Risk: a writer
// that plans over a half-applied tree, or one that finishes the other run
// instead (A37).
func TestAWritingCommandRollsBackAnOpenRecordSaysSoAndGoesOnWithItsOwnPlan(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	before := f.snapshot(fixturePaths()...)
	f.interrupt("run-0", 2, f.threeFiles().spec())
	if f.content("rules/a.yaml") != "status: retired\n" || f.content("state/new.yaml") != "made: yes\n" {
		t.Fatalf("the kill did not leave a half-applied tree: a=%q new=%q", f.content("rules/a.yaml"), f.content("state/new.yaml"))
	}
	if open := f.open(); !slices.Equal(open, []string{"run-0"}) {
		t.Fatalf("open runs %v, want run-0", open)
	}

	o := f.run(f.plan(edit{path: "rules/b.yaml", data: "status: trial\n"}).spec())

	wantDone(t, o)
	if want := []apply.Recovery{{Run: "run-0", Command: "gragas test --apply"}}; !slices.Equal(o.Recovered, want) {
		t.Errorf("recovered %+v, want %+v", o.Recovered, want)
	}
	want := maps.Clone(before)
	want["rules/b.yaml"] = "status: trial\n"
	if after := f.snapshot(fixturePaths()...); !maps.Equal(after, want) {
		t.Errorf("the tree after\n %q\nwant\n %q", after, want)
	}
	if got := f.runOf("run-0").Outcome; got != model.RunRolledBack {
		t.Errorf("run-0 ended %q, want rolled back", got)
	}
	if got := apply.ExtraOf(f.runOf(runID)).Recovered; !slices.Equal(got, []string{"run-0"}) {
		t.Errorf("the run's extra names %q as recovered, want run-0", got)
	}
	if open := f.open(); len(open) != 0 {
		t.Errorf("open runs %v remain", open)
	}
}

// TestAnOpenRecordThatCannotBeRolledBackIsNeverWrittenFrom: a file a person
// changed since the run is not rolled back over: the journal's Recover
// refuses with ErrFileChanged. The writing command ends failed, kind
// recover, naming the open run and why, begins no run of its own, writes
// nothing of its own, and the run stays open. The control is the same kill
// with no edit, which rolls back. Risk: a roll-back that writes over what a
// person wrote.
func TestAnOpenRecordThatCannotBeRolledBackIsNeverWrittenFrom(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]struct{ path, data string }{
		"a file the run replaced, changed since": {"rules/a.yaml", "status: a person's edit\n"},
		"a file the run made, changed since":     {"state/new.yaml", "a person's notes\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.interrupt("run-0", 2, f.threeFiles().spec())
			f.change(edit.path, edit.data)
			before := f.quiet()

			o := f.run(f.plan(edit2("rules/b.yaml", "status: trial\n")).spec())

			if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailRecover || o.Failure.Run() != runID {
				t.Fatalf("ended %q %+v, want failed, kind recover, with the run id", o.Word, o.Failure)
			}
			if o.Cause == nil || !strings.Contains(o.Cause.Error(), "run-0") || !errors.Is(o.Cause, port.ErrFileChanged) {
				t.Errorf("the cause %v does not name run-0 and the changed file", o.Cause)
			}
			if got := f.runs(); !reflect.DeepEqual(got, before) {
				t.Errorf("the journal's runs changed:\n got %+v\nwant %+v", got, before)
			}
			if f.content("rules/b.yaml") != "status: active\n" {
				t.Errorf("b = %q: the command went on with its plan", f.content("rules/b.yaml"))
			}
			if f.content(edit.path) != edit.data {
				t.Errorf("%s = %q, want the person's bytes", edit.path, f.content(edit.path))
			}
			if open := f.open(); !slices.Equal(open, []string{"run-0"}) {
				t.Errorf("open runs %v, want run-0 still", open)
			}
			for _, c := range f.spy.log {
				if strings.HasPrefix(c, "begin ") {
					t.Errorf("the run called %q after a failed recovery", c)
				}
			}
		})
	}
	t.Run("the control, no edit, rolls back", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.interrupt("run-0", 2, f.threeFiles().spec())
		o := f.run(f.plan(edit2("rules/b.yaml", "status: trial\n")).spec())
		wantDone(t, o)
		if f.content("rules/a.yaml") != "status: active\n" || f.content("state/new.yaml") != "<absent>" {
			t.Errorf("a = %q, new = %q, want the killed run rolled back", f.content("rules/a.yaml"), f.content("state/new.yaml"))
		}
	})
}

// edit2 is one edit of a path to data.
func edit2(p, data string) edit { return edit{path: p, data: data} }

// TestTheRefusalOfAChangedFileSaysTheWayOutAndTheWayOutWorks: a recovery
// that finds a file a person changed keeps their bytes and leaves the run
// open, naming it. The way out is the person's: put the file back to what
// the killed run left, or to what it held before, and run the command again;
// the next run rolls the open run back and goes on with its plan. Cases: a
// file the run replaced, a file it made, both, and a replaced file the
// person removed. Risk: a person's edit kept with no way out, so every
// writing command refuses for good.
func TestTheRefusalOfAChangedFileSaysTheWayOutAndTheWayOutWorks(t *testing.T) {
	t.Parallel()
	const a, made = "rules/a.yaml", "state/new.yaml"
	left := map[string]string{a: "status: retired\n", made: "made: yes\n"}
	old := map[string]string{a: "status: active\n"}
	for name, c := range map[string]struct {
		edits map[string]string // "" is the file removed
		// back is what each edited file is put back to: what the killed
		// run left, or what it held before.
		back map[string]string
	}{
		"a file the run replaced":            {edits: map[string]string{a: "status: a person's edit\n"}, back: left},
		"a file the run made":                {edits: map[string]string{made: "a person's notes\n"}, back: left},
		"both":                               {edits: map[string]string{a: "status: a person's edit\n", made: "a person's notes\n"}, back: left},
		"a replaced file the person removed": {edits: map[string]string{a: ""}, back: left},
		"a file put back as it was before":   {edits: map[string]string{a: "status: a person's edit\n"}, back: old},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.interrupt("run-0", 2, f.threeFiles().spec())
			for p, data := range c.edits {
				if data == "" {
					f.remove(p)
					continue
				}
				f.change(p, data)
			}

			o := f.run(f.plan(edit2("rules/b.yaml", "status: trial\n")).spec())

			if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailRecover || o.Cause == nil {
				t.Fatalf("ended %q %+v, want failed, kind recover", o.Word, o.Failure)
			}
			if !strings.Contains(o.Cause.Error(), "run-0") || !errors.Is(o.Cause, port.ErrFileChanged) {
				t.Errorf("the cause does not name run-0 and the changed file: %v", o.Cause)
			}
			for p := range c.edits {
				if data, ok := c.back[p]; ok {
					f.change(p, data) // put the file back
				}
			}

			s := f.plan(edit2("rules/b.yaml", "status: trial\n")).spec()
			s.Run = "run-2"
			again := f.run(s) // run the command again
			wantDone(t, again)
			if want := []apply.Recovery{{Run: "run-0", Command: "gragas test --apply"}}; !slices.Equal(again.Recovered, want) {
				t.Errorf("recovered %+v, want %+v", again.Recovered, want)
			}
			if f.content(a) != "status: active\n" || f.content(made) != "<absent>" || f.content("rules/b.yaml") != "status: trial\n" {
				t.Errorf("a = %q, new = %q, b = %q: want run-0 rolled back and the plan applied", f.content(a), f.content(made), f.content("rules/b.yaml"))
			}
			if open := f.open(); len(open) != 0 {
				t.Errorf("open runs %v remain", open)
			}
		})
	}
}

// recoverLine is the line a reading command names for an interrupted run.
const recoverLine = "gragas journal recover"

// TestAReadingCommandOverAnOpenRecordEndsNotReadyNamingTheRunAndTheRecovery:
// over run-0's open run, the check ends "not ready", naming run-0 and its
// command, with the recovery line it was given as the hint, writes no file of
// the root, changes no run of the journal and puts the lock back. Its
// controls: no open run is ready and changes nothing; a lock another run
// holds is that run writing, "busy"; no recovery line is a wiring failure.
// Risk: a report read from a half-applied tree (A37).
func TestAReadingCommandOverAnOpenRecordEndsNotReadyNamingTheRunAndTheRecovery(t *testing.T) {
	t.Parallel()
	check := apply.Check{Run: "run-9", Command: "gragas status", Recover: recoverLine}
	interrupted := func(t *testing.T) *fixture {
		t.Helper()
		f := newFixture(t)
		f.interrupt("run-0", 1, f.threeFiles().spec())
		return f
	}

	t.Run("not ready", func(t *testing.T) {
		t.Parallel()
		f := interrupted(t)
		snap, before := f.snapshot(fixturePaths()...), f.quiet()
		o, ok := apply.Ready(t.Context(), f.p, f.root, check)
		if ok || o.Word != model.NotReady || o.Refusal == nil {
			t.Fatalf("ready %v, ended %q %+v, want not ready", ok, o.Word, o.Refusal)
		}
		if obs := o.Refusal.Observed(); !strings.Contains(obs, "run-0") || !strings.Contains(obs, "gragas test --apply") {
			t.Errorf("observed %q, want run-0 and its command named", obs)
		}
		if o.Refusal.Hint() != recoverLine {
			t.Errorf("hint %q, want %q", o.Refusal.Hint(), recoverLine)
		}
		if !maps.Equal(f.snapshot(fixturePaths()...), snap) {
			t.Errorf("the check changed the tree")
		}
		f.wantUntouched(before)
		if open := f.open(); !slices.Equal(open, []string{"run-0"}) {
			t.Errorf("open runs %v, want run-0 left for the recovery", open)
		}
		if h, err := f.inner().Lock.Take(t.Context(), f.root, model.RootLock); err != nil {
			t.Errorf("the lock was not put back: %v", err)
		} else if err := f.inner().Lock.Release(h); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the hint is the line it is given", func(t *testing.T) {
		t.Parallel()
		f := interrupted(t)
		c := check
		c.Recover = "gragas rule retire x --apply"
		if o, _ := apply.Ready(t.Context(), f.p, f.root, c); o.Refusal == nil || o.Refusal.Hint() != c.Recover {
			t.Errorf("ended %q %+v, want the hint %q", o.Word, o.Refusal, c.Recover)
		}
	})
	t.Run("busy while another run holds the lock", func(t *testing.T) {
		t.Parallel()
		f := interrupted(t)
		before := f.quiet()
		f.w.HoldLock(f.root, model.RootLock, instant().Unix())
		o, ok := apply.Ready(t.Context(), f.p, f.root, check)
		if ok || o.Word != model.Busy || o.Refusal == nil || !strings.Contains(o.Refusal.Observed(), "run-0") {
			t.Fatalf("ready %v, ended %q %+v, want busy naming run-0", ok, o.Word, o.Refusal)
		}
		f.wantUntouched(before)
	})
	t.Run("the control, nothing open, is ready", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		wantDone(t, f.run(f.plan(edit{path: "rules/a.yaml", data: "status: retired\n"}).spec()))
		before := f.quiet()
		if o, ok := apply.Ready(t.Context(), f.p, f.root, check); !ok || o.Word != "" {
			t.Errorf("ready %v, ended %q %+v %+v", ok, o.Word, o.Refusal, o.Failure)
		}
		f.wantUntouched(before)
	})
	t.Run("no recovery line is wiring", func(t *testing.T) {
		t.Parallel()
		f := interrupted(t)
		c := check
		c.Recover = ""
		if o, ok := apply.Ready(t.Context(), f.p, f.root, c); ok || o.Failure == nil || o.Failure.Kind() != apply.FailWiring {
			t.Errorf("ready %v, ended %q %+v, want failed wiring", ok, o.Word, o.Failure)
		}
	})
}
