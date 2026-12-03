package root

import (
	"context"
	"sync"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// lockWrapper is a Lock a test sets on Process.World that attach hands the
// world's own Lock, to pass to.
type lockWrapper interface{ wrap(l port.Lock) }

// refusingRunLock answers every Take of the run lock with err, and keeps the
// root each was handed. Nothing else is asked of it: a run refused its run
// lock takes no other.
type refusingRunLock struct {
	port.Lock
	err   error
	roots *[]model.Root
}

func (k refusingRunLock) Take(_ context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if k.roots != nil {
		*k.roots = append(*k.roots, root)
	}
	if which != model.RunLock {
		panic("a run refused its run lock took the " + string(which) + " lock")
	}
	return model.Hold{}, k.err
}

// countingLock passes every call to the world's Lock and keeps each hold it
// answered and each it released, in order.
type countingLock struct {
	port.Lock
	mu       sync.Mutex
	taken    []model.Hold
	released []model.Hold
}

func (k *countingLock) wrap(l port.Lock) { k.Lock = l }

func (k *countingLock) Take(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	h, err := k.Lock.Take(ctx, root, which)
	k.took(h, err)
	return h, err
}

func (k *countingLock) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	h, err := k.Lock.Wait(ctx, root, which)
	k.took(h, err)
	return h, err
}

func (k *countingLock) took(h model.Hold, err error) {
	if err != nil {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.taken = append(k.taken, h)
}

func (k *countingLock) Release(h model.Hold) error {
	err := k.Lock.Release(h)
	if err == nil {
		k.mu.Lock()
		defer k.mu.Unlock()
		k.released = append(k.released, h)
	}
	return err
}

// of is how many holds of which were taken and released.
func (k *countingLock) of(which model.Lock) (taken, released int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, h := range k.taken {
		if h.Which == which {
			taken++
		}
	}
	for _, h := range k.released {
		if h.Which == which {
			released++
		}
	}
	return taken, released
}

// failingLogWait passes every call to the world's Lock, but the log lock's
// waits numbered from, up to and with to, fail as a wait that ran out does.
type failingLogWait struct {
	port.Lock
	from, to, waits int
}

func (k *failingLogWait) wrap(l port.Lock) { k.Lock = l }

func (k *failingLogWait) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if which == model.LogLock {
		k.waits++
		if k.waits >= k.from && k.waits <= k.to {
			return model.Hold{}, context.DeadlineExceeded
		}
	}
	return k.Lock.Wait(ctx, root, which)
}
