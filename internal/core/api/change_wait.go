package coreapi

// How long a change waits for the project's lock, and what it says meanwhile.

import (
	"context"
	"errors"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// LockWait is how long an apply waits for another run that holds the root
// lock before it ends busy: a command typed while another ends
// within the time it takes is not refused.
const LockWait = 2 * time.Second

// OnWaiting sets what an apply calls once when it has waited a while for the
// root lock, a line for the person; none by default.
func (c *Change) OnWaiting(f func()) { c.waiting = f }

// WaitFor sets how long an apply waits for the root lock; LockWait by default,
// and zero takes it at once.
func (c *Change) WaitFor(d time.Duration) { c.lockWait = d }

// waitForRoot is the take of the root lock that waits up to wait for another
// run to put it back: a quarter of wait, then waiting() once, then the rest,
// then one Take more, so a lock still held answers what Take answers and the
// busy that follows says the same words as a run that never waited. A wait
// of zero is Take.
//
// A part whose own time ran out is a part that found the lock held, whatever
// the lock answers: a Wait that begins after its deadline, as a loaded machine
// may have it, answers the context's error alone, and
// that is no failure of this run. Only the caller's ctx ending ends the take.
func waitForRoot(wait time.Duration, waiting func()) func(context.Context, port.Lock, model.Root) (model.Hold, error) {
	return func(ctx context.Context, l port.Lock, root model.Root) (model.Hold, error) {
		hold, err := l.Take(ctx, root, model.RootLock)
		if !errors.Is(err, port.ErrHeld) || wait <= 0 {
			return hold, err
		}
		notice := wait / 4
		for i, limit := range []time.Duration{notice, wait - notice} {
			if i == 1 && waiting != nil {
				waiting()
			}
			wctx, cancel := context.WithTimeout(ctx, limit)
			hold, err = l.Wait(wctx, root, model.RootLock)
			held := errors.Is(err, port.ErrHeld) || wctx.Err() != nil
			cancel()
			if err == nil || ctx.Err() != nil || !held {
				return hold, err
			}
		}
		return l.Take(ctx, root, model.RootLock)
	}
}
