package fs

import (
	"fmt"

	"github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/port"
)

// notOwned is o, the owned read's refusal, as the port has it: it matches
// port.ErrNotOwned and the port's error of o's reason, where it has one, and
// keeps o, and so its Refusal.
func notOwned(o *trust.Owned) error {
	if r := reasonErr(o.Reason); r != nil {
		return fmt.Errorf("%w: %w: %w", port.ErrNotOwned, r, o)
	}
	return fmt.Errorf("%w: %w", port.ErrNotOwned, o)
}

// reasonErr is the port's error of the reason r of an owned read's refusal,
// nil for trust.Other.
func reasonErr(r trust.Reason) error {
	switch r {
	case trust.ByOther:
		return port.ErrOwnedByOther
	case trust.Writable:
		return port.ErrOwnedWritable
	case trust.IsLink:
		return port.ErrOwnedLink
	case trust.NotRegular:
		return port.ErrOwnedNotRegular
	case trust.TooLong:
		return port.ErrOwnedTooLong
	case trust.OnMount:
		return port.ErrOwnedMount
	case trust.MountEntry:
		return port.ErrOwnedMountEntry
	case trust.FolderAbove:
		return port.ErrOwnedFolderAbove
	case trust.Other:
	}
	return nil
}
