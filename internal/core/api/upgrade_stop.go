package coreapi

// How an upgrade that can't go on stops.

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// upgradeStop is a project an upgrade will not plan for: the word it ends on,
// what it found, and what to do.
type upgradeStop struct {
	word model.Word
	msg  string
	wayOn
	// cause is what errors.Is finds in the stop, nil for none.
	cause error
}

// errNoLock is the cause of the stop of a project that has no lock.
var errNoLock = errors.New("the project has no lock")

func (e *upgradeStop) Error() string { return e.msg }

func (e *upgradeStop) Unwrap() error { return e.cause }

// upgradeStopped is how an upgrade ends that has no plan, over err, the stop of
// its first reading: a project at its target, root, has nothing to upgrade, or a
// yes nothing records, but for one with an open run, which is not ready.
func upgradeStopped(ctx context.Context, p port.Ports, ask model.ChangeAsk, ua UpgradeAsk, root model.Root, err error) (*Change, *model.Refusal, error) {
	if errors.Is(err, ErrNothingToUpgrade) {
		return nothingToChange(ctx, p, root, ask, err)
	}
	if errors.Is(err, errYesAtLock) {
		if open, unread := openAtPin(ctx, p, ask, ua.Project.NamesFile, ua.Start, ua.PinFile); open != nil || unread != nil {
			return nil, open, unread
		}
	}
	r, _, err := upgradeEnding(err)
	return nil, r, err
}
