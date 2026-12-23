package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/port"
)

// holdApply takes the root lock for an apply and hands back its release,
// waiting as the ask's Reads says for another run to put it back, as a read
// holds it for a while. A dry run writes nothing and holds it over no more than one
// version ask. A lock still held comes back as held, the run's busy ending,
// with no error.
func holdApply(ctx context.Context, p port.Ports, ask ProveAsk) (release func() error, held, err error) {
	if !ask.Apply {
		return func() error { return nil }, nil, nil
	}
	hold, err := ask.Reads.take(ctx, p.Lock, ask.Root)
	if err != nil {
		err = fmt.Errorf("the root lock could not be taken: %w", err)
	}
	if errors.Is(err, port.ErrHeld) {
		return nil, err, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("hold the lock: %w", err)
	}
	release = func() error { return p.Lock.Release(hold) }
	// Under the hold, before a case runs: the tested set may leave no version
	// to ask, and the grid's run cannot begin beside an open one.
	if err := settleDeadRead(p.FileJournal, ask.Root); err != nil {
		return nil, nil, errors.Join(err, release())
	}
	return release, nil, nil
}

// waitingPorts is p with a journal the version asks take their turn through.
func waitingPorts(ctx context.Context, p port.Ports, ask ProveAsk) port.Ports {
	reads := ask.Reads
	if ask.Apply {
		reads = reads.Holding()
	}
	p.FileJournal = reads.journal(ctx, p.FileJournal)
	return p
}
