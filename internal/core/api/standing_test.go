package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// readers are the reading commands' compositions that ask the root's
// standing before they read it: validate's, attention's and history's.
func readers() map[string]func(context.Context, *journalWorld) error {
	return map[string]func(context.Context, *journalWorld) error{
		"validate": func(ctx context.Context, j *journalWorld) error {
			_, err := coreapi.Validate(ctx, j.ports, j.root, "")
			return err
		},
		"attention": func(ctx context.Context, j *journalWorld) error {
			_, err := coreapi.Attention(ctx, j.ports, j.root, j.ports.Schema)
			return err
		},
		"history": func(ctx context.Context, j *journalWorld) error {
			_, err := coreapi.History(ctx, j.ports, coreapi.HistoryAsk{Root: j.root})
			return err
		},
	}
}

// runsIn is how many runs the root's journal lists.
func (j *journalWorld) runsIn() int {
	j.t.Helper()
	l, err := coreapi.JournalList(j.t.Context(), j.ports, j.root)
	if err != nil {
		j.t.Fatal(err)
	}
	return len(l.Runs)
}

// TestAReaderOverAnOpenRecordIsBusyWhileItsRunWritesAndNotReadyOnceItWasInterrupted:
// a reading command asks the standing apply.Stand finds (A37). A root with
// no open run is read. An open run whose root lock another run holds is
// writing now: the reader ends busy and says to wait, never to recover a live
// run. An open run with the lock free was interrupted: not ready, naming the
// run and journal recover. Each control turns one standing into the next:
// the lock put back turns busy into interrupted, the run closed turns
// interrupted into read. The reader writes nothing in any of them. Planted
// failures: a reader that does not ask the standing reads an open root; one
// that calls every open run interrupted tells the person to recover a live
// run.
func TestAReaderOverAnOpenRecordIsBusyWhileItsRunWritesAndNotReadyOnceItWasInterrupted(t *testing.T) {
	t.Parallel()
	for name, read := range readers() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			j := newJournalWorld(t, goodBook())
			j.w.SeedSchemas(validateSchemas()...)
			if err := read(ctx, j); err != nil {
				t.Fatalf("a root with no open run = %v, want it read", err)
			}

			j.copied("run-open", "rulebook.yaml", "x", true, now)
			j.w.HoldLock(j.root, model.RootLock, 1794132000)
			runs, writes := j.runsIn(), len(j.w.Writes)
			err := read(ctx, j)
			if !coreapi.IsOpenRecord(err) || coreapi.OpenWord(err) != model.Busy || coreapi.OpenNext(err) != coreapi.WaitLine ||
				!strings.Contains(err.Error(), "run-open") || !strings.Contains(err.Error(), "1794132000") {
				t.Fatalf("an open run that holds the lock = %v (%s, %q), want busy naming the run and its holder, and to wait",
					err, coreapi.OpenWord(err), coreapi.OpenNext(err))
			}

			j.w.FreeLock(j.root, model.RootLock)
			err = read(ctx, j)
			if !coreapi.IsOpenRecord(err) || !errors.Is(err, coreapi.ErrNotReady) || coreapi.OpenWord(err) != model.NotReady ||
				coreapi.OpenNext(err) != coreapi.RecoverLine || !strings.Contains(err.Error(), "run-open") {
				t.Fatalf("an open run with the lock free = %v (%s, %q), want not ready naming the run and journal recover",
					err, coreapi.OpenWord(err), coreapi.OpenNext(err))
			}
			if j.runsIn() != runs || len(j.w.Writes) != writes {
				t.Errorf("the reader wrote: %d runs and %d writes after, %d and %d before", j.runsIn(), len(j.w.Writes), runs, writes)
			}

			j.closed("run-open", "rolled back", "", "", "", now+1)
			if err := read(ctx, j); err != nil {
				t.Errorf("a closed run still refuses: %v", err)
			}
		})
	}
}
