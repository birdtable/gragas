package contracttest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// LockSetup is the Lock under test as two views that contend, as two runs of
// gragas do: A and B over one state folder, two roots they may lock, both
// opened, and Since, which reads from a busy answer the start time it names.
// Elsewhere, when set, makes a lock held by another run than B and answers
// its start time and the way to free it, for a setup whose A and B are one
// run; when nil, A's Take is that other run.
type LockSetup struct {
	A, B        port.Lock
	Root, Other model.Root
	Since       func(err error) (since int64, named bool)
	Elsewhere   func(t *testing.T, root model.Root, which model.Lock) (since int64, free func())
}

// LockMaker makes the setup for one subtest.
type LockMaker func(t *testing.T) LockSetup

// Lock runs the Lock suite against the port build answers.
func Lock(t *testing.T, build LockMaker) {
	t.Helper()
	lockTaking(t, build)
	lockSeparate(t, build)
	lockOrder(t, build)
	lockReleasing(t, build)
	lockWaiting(t, build)
}

// takeFor takes a lock and fails the test when it is not given.
func takeFor(t *testing.T, l port.Lock, root model.Root, which model.Lock) model.Hold {
	t.Helper()
	h, err := l.Take(t.Context(), root, which)
	if err != nil {
		t.Fatalf("Take(%s, %s) = %v", root, which, err)
	}
	return h
}

// giveBack releases a hold and fails the test when it is refused.
func giveBack(t *testing.T, l port.Lock, h model.Hold) {
	t.Helper()
	if err := l.Release(h); err != nil {
		t.Fatalf("Release(%+v) = %v", h, err)
	}
}

func lockTaking(t *testing.T, build LockMaker) {
	t.Helper()
	t.Run("a lock taken records the time and is held until released", func(t *testing.T) {
		s := build(t)
		a, b, root := s.A, s.B, s.Root
		h := takeFor(t, a, root, model.RootLock)
		if h.Root != root || h.Which != model.RootLock || h.Since <= 0 {
			t.Errorf("Take = %+v, want a hold of the root lock with its start time", h)
		}
		if _, err := b.Take(t.Context(), root, model.RootLock); !errors.Is(err, port.ErrHeld) {
			t.Errorf("a second take = %v, want ErrHeld", err)
		}
		giveBack(t, a, h)
		giveBack(t, b, takeFor(t, b, root, model.RootLock))
	})
	t.Run("a busy answer says since when and gives no hold", func(t *testing.T) {
		s := build(t)
		a, b, root := s.A, s.B, s.Root
		h := takeFor(t, a, root, model.RootLock)
		got, err := b.Take(t.Context(), root, model.RootLock)
		if since, named := s.Since(err); !errors.Is(err, port.ErrHeld) || !named || since != h.Since {
			t.Errorf("a held lock = %v, want ErrHeld naming since %d", err, h.Since)
		}
		if got != (model.Hold{}) {
			t.Errorf("a held lock answered the hold %+v, want the zero hold", got)
		}
		if err := b.Release(got); err == nil {
			t.Error("the zero hold was released")
		}
		// Given back, as every case gives back what it takes: a lock file
		// still open is one Windows will not let the test's cleanup remove.
		giveBack(t, a, h)
	})
}

func lockSeparate(t *testing.T, build LockMaker) {
	t.Helper()
	t.Run("the root lock and the scratch lock, and two roots, are separate", func(t *testing.T) {
		s := build(t)
		a, b, root, other := s.A, s.B, s.Root, s.Other
		cases := []struct {
			root  model.Root
			which model.Lock
		}{{root, model.ScratchLock}, {other, model.RootLock}}
		if len(cases) == 0 {
			t.Fatal("no lock to take beside the root lock")
		}
		for _, c := range cases {
			h := takeFor(t, a, root, model.RootLock)
			giveBack(t, b, takeFor(t, b, c.root, c.which))
			giveBack(t, a, h)
		}
	})
	// The scratch folders of every root are made in one folder, so a clear
	// from one root that took only its own scratch lock would remove the
	// folder a run of another root holds.
	t.Run("the scratch lock is one for every root", func(t *testing.T) {
		s := build(t)
		a, b, root, other := s.A, s.B, s.Root, s.Other
		h := takeFor(t, a, root, model.ScratchLock)
		if got, err := b.Take(t.Context(), other, model.ScratchLock); !errors.Is(err, port.ErrHeld) || got != (model.Hold{}) {
			t.Errorf("the scratch lock of another root while one is held = %+v, %v, want ErrHeld and no hold", got, err)
		}
		giveBack(t, a, h)
		giveBack(t, b, takeFor(t, b, other, model.ScratchLock))
	})
}

func lockOrder(t *testing.T, build LockMaker) {
	t.Helper()
	t.Run("root then scratch is the order", func(t *testing.T) {
		su := build(t)
		a, root := su.A, su.Root
		r := takeFor(t, a, root, model.RootLock)
		s := takeFor(t, a, root, model.ScratchLock)
		giveBack(t, a, s)
		giveBack(t, a, r)
	})
	t.Run("scratch then root is refused, and not as held", func(t *testing.T) {
		su := build(t)
		a, root := su.A, su.Root
		s := takeFor(t, a, root, model.ScratchLock)
		if h, err := a.Take(t.Context(), root, model.RootLock); err == nil || errors.Is(err, port.ErrHeld) || h != (model.Hold{}) {
			t.Errorf("root after scratch = %+v, %v, want an error of its own and no hold", h, err)
		}
		giveBack(t, a, s)
		giveBack(t, a, takeFor(t, a, root, model.RootLock))
	})
}

func lockReleasing(t *testing.T, build LockMaker) {
	t.Helper()
	t.Run("a release of a lock not held, or twice, is an error", func(t *testing.T) {
		s := build(t)
		a, root := s.A, s.Root
		if err := a.Release(model.Hold{Root: root, Which: model.RootLock, Since: 1}); err == nil {
			t.Error("a lock never taken was released")
		}
		h := takeFor(t, a, root, model.RootLock)
		giveBack(t, a, h)
		if err := a.Release(h); err == nil {
			t.Error("a lock was released twice")
		}
	})
	t.Run("a context that ended takes nothing, and a release needs none", func(t *testing.T) {
		s := build(t)
		a, b, root, other := s.A, s.B, s.Root, s.Other
		ctx, cancel := context.WithCancel(t.Context())
		h, err := a.Take(ctx, root, model.RootLock)
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		if _, err := b.Take(ctx, other, model.RootLock); !errors.Is(err, context.Canceled) {
			t.Errorf("a take on an ended context = %v, want context.Canceled", err)
		}
		giveBack(t, a, h)
		giveBack(t, b, takeFor(t, b, root, model.RootLock))
		giveBack(t, b, takeFor(t, b, other, model.RootLock))
	})
}

// holdElsewhere makes the lock which of root held by another run than B:
// by Elsewhere when the setup gives it, by A's Take when not. It answers
// the start time the hold records and the way to free it.
func holdElsewhere(t *testing.T, s LockSetup, root model.Root, which model.Lock) (since int64, free func()) {
	t.Helper()
	if s.Elsewhere != nil {
		return s.Elsewhere(t, root, which)
	}
	h := takeFor(t, s.A, root, which)
	return h.Since, func() { giveBack(t, s.A, h) }
}

func lockWaiting(t *testing.T, build LockMaker) {
	t.Helper()
	// A context that has ended before Wait begins is the caller's error,
	// not the lock's: no lock is looked at, so none is called held, whether
	// another run holds it or not.
	t.Run("a wait on an ended context answers its error alone and takes nothing", func(t *testing.T) {
		s := build(t)
		b, root, other := s.B, s.Root, s.Other
		_, free := holdElsewhere(t, s, root, model.RootLock)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		for _, r := range []model.Root{root, other} {
			got, err := b.Wait(ctx, r, model.RootLock)
			if !errors.Is(err, context.Canceled) || errors.Is(err, port.ErrHeld) || got != (model.Hold{}) {
				t.Errorf("Wait(%s) on an ended context = %+v, %v, want context.Canceled alone and no hold", r, got, err)
			}
		}
		free()
		giveBack(t, b, takeFor(t, b, root, model.RootLock))
		giveBack(t, b, takeFor(t, b, other, model.RootLock))
	})
	// A context that ends while Wait waits on another run's hold ends the
	// wait as held, and as the context's end: both are true.
	t.Run("a wait on a held lock ends at its context, held and with the context's error", func(t *testing.T) {
		s := build(t)
		b, root := s.B, s.Root
		since, free := holdElsewhere(t, s, root, model.RootLock)
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		got, err := b.Wait(ctx, root, model.RootLock)
		if !errors.Is(err, port.ErrHeld) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Wait on a held lock until its context ends = %v, want ErrHeld and context.DeadlineExceeded", err)
		}
		if named, ok := s.Since(err); !ok || named != since {
			t.Errorf("Wait on a held lock = %v, want it to name since %d", err, since)
		}
		if got != (model.Hold{}) {
			t.Errorf("Wait on a held lock answered the hold %+v, want the zero hold", got)
		}
		free()
		giveBack(t, b, takeFor(t, b, root, model.RootLock))
	})
}
