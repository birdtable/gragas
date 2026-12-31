package coreapi_test

import (
	"errors"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNothingToChangeIsNotDoneOverAKilledRun: tags add, tags remove, upgrade,
// upgrade with a publisher and raise, each killed after any one of its writes and
// typed again, end not ready, never done or refused. Where the files written hide
// the change, the line given is the one that recovers. That line rolls the run
// back, the command typed again then writes its change, and only after that does
// it end as it does with nothing to change: done, or refused in its own words.
//
// Risk: a project whose files may be half written is told it is done, or that
// nothing waits, and the next command that writes there takes the change back.
// Planted: the done ending, and each refusal, given with no look at the open runs.
func TestNothingToChangeIsNotDoneOverAKilledRun(t *testing.T) {
	t.Parallel()
	tags := func(t *testing.T, remove bool) (*porttest.World, model.Root, askFor) {
		t.Helper()
		w, root, project, _ := pinnedProject(t, "1.1.0")
		w.SeedSchemas("v3/history.schema.json")
		ask := func(remove bool) askFor {
			line := "gragas tags add part:web"
			if remove {
				line = "gragas tags remove part:web"
			}
			return func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
				return coreapi.TagsProject(t.Context(), p,
					model.ChangeAsk{Root: root, Command: line, Applies: line + " --apply", Who: testWho, Run: run, Engine: "1"},
					coreapi.PlacesAsk{Start: string(root), PinFile: pinFile, Project: project, Tag: "part:web", Remove: remove})
			}
		}
		if remove {
			appliedOf(t, w.Ports(), "added", ask(false))
		}
		return w.World, root, ask(remove)
	}
	for name, c := range map[string]struct {
		done error  // how it ends with nothing to change, nil for a refusal
		says string // what that refusal says, and its way on
		in   func(t *testing.T) (*porttest.World, model.Root, askFor)
	}{
		"tags add": {coreapi.ErrTagUnchanged, "", func(t *testing.T) (*porttest.World, model.Root, askFor) {
			t.Helper()
			return tags(t, false)
		}},
		"tags remove": {coreapi.ErrTagUnchanged, "", func(t *testing.T) (*porttest.World, model.Root, askFor) {
			t.Helper()
			return tags(t, true)
		}},
		"upgrade": {coreapi.ErrNothingToUpgrade, "", func(t *testing.T) (*porttest.World, model.Root, askFor) {
			t.Helper()
			u := upMoved(t)
			w := upWorld(t, u)
			return w, upRepo, func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
				u.run = run
				return upgradeWith(t, p, w, u)
			}
		}},
		"upgrade --publisher": {nil, "the project is at release 1.2.0 already, so the upgrade records no yes; gragas init --publisher birch --apply", func(t *testing.T) (*porttest.World, model.Root, askFor) {
			t.Helper()
			u := codeMove{now: []bookCheck{{name: "no-dots", publisher: "birch", text: "b"}}}.project(t)
			w := upWorld(t, u)
			return w, upRepo, func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
				return coreapi.Upgrade(t.Context(), p,
					model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: run},
					coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Version: "1.2.0", Publishers: []string{"birch"}, Project: u.asked(w)})
			}
		}},
		"raise": {nil, "nothing of rule std.errors.1 waits to be raised; gragas status", func(t *testing.T) (*porttest.World, model.Root, askFor) {
			t.Helper()
			u, to := upgradeThatWaits(t)
			u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				t.Helper()
				joins(w, rootOf(t, w))
				approvesShipped(w, to)
			}
			w := upWorld(t, u)
			if out := planned(t, w, u).Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the upgrade ended %+v (%v)", out, out.Refusal)
			}
			const line = "gragas raise std.errors.1"
			return w, upRepo, func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
				return coreapi.Raise(t.Context(), p, model.ChangeAsk{Command: line, Applies: line + " --apply", Who: testWho, Run: run},
					coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)}, "std.errors.1")
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hidden := 0
			for n := 1; ; n++ {
				w, root, ask := c.in(t)
				if !diesAfter(t, w, root, n, ask) {
					break
				}
				if notReadyAgain(t, n, w, ask) {
					hidden++
				}
				got, err := coreapi.JournalRecover(t.Context(), w.Ports(), root, model.RecoverAsk{Run: "recover-1", Engine: "1"})
				if err != nil || got.Word != model.Done || len(got.Recovered) != 1 {
					t.Fatalf("killed after %d writes, the line that recovers: %+v, %v; want done with one run rolled back", n, got, err)
				}
				appliedOf(t, w.Ports(), "again-2", ask)
				ch, refused, err := ask(w.Ports(), "again-3")
				says := ""
				if refused != nil {
					says = refused.Observed() + "; " + refused.Hint()
				}
				if ch != nil || says != c.says || !errors.Is(err, c.done) {
					t.Errorf("killed after %d writes, with no run open: %q, %v; want %q, %v", n, says, err, c.says, c.done)
				}
			}
			if hidden == 0 {
				t.Error("no write of the killed run hid the change, so the case shows nothing")
			}
		})
	}
}

// askFor is a command asked for through the ports, in the run named.
type askFor func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error)

// diesAfter applies the change ask makes in w, killed once n of its files are
// written, and says whether it got that far.
func diesAfter(t *testing.T, w *porttest.World, root model.Root, n int, ask askFor) (died bool) {
	t.Helper()
	p, left := w.Ports(), n
	p.FileJournal = killingJournal{FileJournal: p.FileJournal, left: &left}
	ch, refused, err := ask(p, "killed-1")
	if refused != nil || err != nil {
		t.Fatalf("the run to kill: %s, %v; want a change", said(refused), err)
	}
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		if v != (killed{}) {
			panic(v)
		}
		w.Kill(root)
		died = true
	}()
	ch.Apply(t.Context(), "")
	return false
}

// notReadyAgain asks again over the run killed after n writes, which has to end
// not ready, and says whether the files hid the change: then there is no plan,
// and the way on has to be the line that recovers.
func notReadyAgain(t *testing.T, n int, w *porttest.World, ask askFor) (hidden bool) {
	t.Helper()
	ch, refused, err := ask(w.Ports(), "again-1")
	if ch != nil {
		if out, ok := ch.Preview(t.Context()); ok || out.Word != model.NotReady {
			t.Errorf("killed after %d writes, the plan ended %q: %s, %v; want not ready", n, out.Word, said(out.Refusal), out.Cause)
		}
		return false
	}
	if err != nil || refused == nil || refused.Word() != model.NotReady || refused.Hint() != coreapi.RecoverLine {
		t.Errorf("killed after %d writes: %s, %v; want not ready and the line %q", n, said(refused), err, coreapi.RecoverLine)
	}
	return true
}

// appliedOf applies the change ask makes in the run named, which has to write it.
func appliedOf(t *testing.T, p port.Ports, run string, ask askFor) {
	t.Helper()
	ch, refused, err := ask(p, run)
	if refused != nil || err != nil {
		t.Fatalf("%s: %s, %v; want a change", run, said(refused), err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("%s ended %q, nothing to write %v: %s, %v; want done", run, out.Word, out.Nothing, said(out.Refusal), out.Cause)
	}
}

// TestASwitchTypedAgainOverAKilledOneIsNotReady: a switch killed after any one of
// its writes and typed again ends not ready. Once its pin is written the way on
// is the line that recovers, and no edit of the pin and no upgrade is named.
//
// Risk: the pin a killed run left is taken for the project's own, and its reader
// is told to change it by hand. Planted: the stop given with no look at the open
// runs.
func TestASwitchTypedAgainOverAKilledOneIsNotReady(t *testing.T) {
	t.Parallel()
	hidden := 0
	for n := 1; ; n++ {
		s := swProject{}
		w := s.world(t)
		if !s.killedAt(t, w, n) {
			break
		}
		if notReadyAgain(t, n, w, func(p port.Ports, run string) (*coreapi.Change, *model.Refusal, error) {
			s.run = run
			return s.over(t, p, w)
		}) {
			hidden++
		}
	}
	// the pin, the lock and the history
	if hidden != 3 {
		t.Errorf("%d writes hid the switch, want 3", hidden)
	}
}
