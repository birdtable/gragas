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
		short, ok := errors.AsType[interface {
			error
			WithoutFolder() error
		}](err)
		if !ok {
			t.Fatalf("a held lock = %v, want one that can be said without its folder", err)
		}
		bare := short.WithoutFolder()
		if since, named := s.Since(bare); !errors.Is(bare, port.ErrHeld) || !named || since != h.Since {
			t.Errorf("a held lock without its folder = %v, want ErrHeld naming since %d", bare, h.Since)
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
	t.Run("the run lock, the root lock and the log lock, and two roots, are separate", func(t *testing.T) {
		s := build(t)
		a, b, root, other := s.A, s.B, s.Root, s.Other
		type lock struct {
			root  model.Root
			which model.Lock
		}
		// Each pair is taken in the order, the run lock first and the log lock
		// last, as A and B may be one Lock that holds both.
		for _, pair := range [][2]lock{
			{{root, model.RunLock}, {root, model.RootLock}},
			{{root, model.RootLock}, {root, model.LogLock}},
			{{root, model.RootLock}, {other, model.RootLock}},
			{{other, model.RunLock}, {root, model.RootLock}},
		} {
			h := takeFor(t, a, pair[0].root, pair[0].which)
			giveBack(t, b, takeFor(t, b, pair[1].root, pair[1].which))
			giveBack(t, a, h)
		}
	})
	// A writing run holds the run lock of its root for its life: a second
	// writing run of that root is busy, and a run of another root is not.
	t.Run("the run lock is one for each root", func(t *testing.T) {
		s := build(t)
		a, b, root, other := s.A, s.B, s.Root, s.Other
		h := takeFor(t, a, root, model.RunLock)
		if got, err := b.Take(t.Context(), root, model.RunLock); !errors.Is(err, port.ErrHeld) || got != (model.Hold{}) {
			t.Errorf("the run lock of a root while it is held = %+v, %v, want ErrHeld and no hold", got, err)
		}
		giveBack(t, b, takeFor(t, b, other, model.RunLock))
		giveBack(t, a, h)
	})
	// Every root's runs append to one file of the account, so the lock held
	// around one line of it is one for every root.
	t.Run("the log lock is one for every root", func(t *testing.T) {
		s := build(t)
		a, b, root, other := s.A, s.B, s.Root, s.Other
		h := takeFor(t, a, root, model.LogLock)
		if got, err := b.Take(t.Context(), other, model.LogLock); !errors.Is(err, port.ErrHeld) || got != (model.Hold{}) {
			t.Errorf("the log lock of another root while one is held = %+v, %v, want ErrHeld and no hold", got, err)
		}
		giveBack(t, a, h)
		giveBack(t, b, takeFor(t, b, other, model.LogLock))
	})
}

func lockOrder(t *testing.T, build LockMaker) {
	t.Helper()
	// An --apply run holds its run lock and then takes its own root lock, as
	// apply does: the two are apart, so it never waits on itself.
	t.Run("run, then root, then log is the order", func(t *testing.T) {
		su := build(t)
		a, root := su.A, su.Root
		run := takeFor(t, a, root, model.RunLock)
		r := takeFor(t, a, root, model.RootLock)
		l := takeFor(t, a, root, model.LogLock)
		giveBack(t, a, l)
		giveBack(t, a, r)
		giveBack(t, a, run)
	})
	for _, c := range []struct{ first, then model.Lock }{
		{model.LogLock, model.RootLock},
		{model.LogLock, model.RunLock},
		{model.RootLock, model.RunLock},
	} {
		t.Run(string(c.first)+" then "+string(c.then)+" is refused, and not as held", func(t *testing.T) {
			su := build(t)
			a, root := su.A, su.Root
			h := takeFor(t, a, root, c.first)
			if got, err := a.Take(t.Context(), root, c.then); err == nil || errors.Is(err, port.ErrHeld) || got != (model.Hold{}) {
				t.Errorf("%s after %s = %+v, %v, want an error of its own and no hold", c.then, c.first, got, err)
			}
			giveBack(t, a, h)
			giveBack(t, a, takeFor(t, a, root, c.then))
		})
	}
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
