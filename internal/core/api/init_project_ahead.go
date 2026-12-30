package coreapi

// What a command reads of the release before the plan of init is made.

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// AtItsHash is f with the content hash of the release it names, read as the
// plan reads it, so a command can say the hash in the lines the plan is made
// with. A form that gives one is answered as it is. A release that could not
// be read leaves none, and the plan of the form answered ends on that error
// and reads no second time: a later read that went well would make a plan
// whose lines name no hash.
func (f ProjectInit) AtItsHash(ctx context.Context, p port.Ports, root model.Root) ProjectInit {
	if f.ContentHash != "" {
		return f
	}
	// a form the pin refuses reads nothing, its --from source least of all
	over, err := f.overPin(ctx, p, root)
	if err != nil {
		f.unread = err
		return f
	}
	got, err := readRelease(ctx, p, over)
	if err != nil {
		f.unread = err
		return f
	}
	f.ContentHash = got.held.Hash
	return f
}

// Tried is f once the release its plan is of was read, and why it could not
// be: the plan of the form answered ends on that and reads no second time. A
// form the project's pin refuses is answered as it is, with no release read:
// its plan says why.
func (f ProjectInit) Tried(ctx context.Context, p port.Ports, root model.Root) (ProjectInit, error) {
	if over, err := f.overPin(ctx, p, root); err == nil {
		_, f.unread = readRelease(ctx, p, over)
	}
	return f, f.unread
}
