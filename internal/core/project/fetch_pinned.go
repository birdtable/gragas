package project

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/model"
)

// pinnedCopy is what the cache holds of release version, which a pin names
// past the lock: FetchMissing with no copy; FetchHeld for one that is what its
// tag states, which fetch keeps and asks the source nothing about; FetchFirst
// for one whose tag states no fingerprint, which nothing vouches for and
// nothing replaces; and FetchChanged for one that is not what its tag states.
// The dry run and the fetch both ask it. It removes nothing.
func (f fetching) pinnedCopy(ctx context.Context, version string, stated Stated) (model.FetchState, string, model.Root, error) {
	got, sum, err := f.held(ctx, version)
	switch {
	case err != nil:
		return "", "", "", err
	case got.Root == "":
		return model.FetchMissing, "", "", nil
	}
	to, err := f.heldToTag(version, got.Info, sum, stated)
	var refused *TagRefused
	switch {
	case errors.As(err, &refused):
		return model.FetchChanged, sum, got.Root, nil
	case err != nil:
		return "", "", "", err
	case to == model.FetchHeldToTag:
		return model.FetchHeld, sum, got.Root, nil
	}
	return model.FetchFirst, sum, got.Root, nil
}

// bringPinned leaves release version of a pin past the lock in the cache where
// its tag states its fingerprint. A copy is removed only when it is not what
// its own tag states.
func (f fetching) bringPinned(ctx context.Context, version string, stated Stated) (brought, error) {
	state, sum, book, err := f.pinnedCopy(ctx, version, stated)
	switch {
	case err != nil:
		return brought{}, err
	case state == model.FetchHeld || state == model.FetchFirst:
		return brought{state: state, sum: sum}, nil
	case state == model.FetchChanged:
		if err := f.discard(ctx, version, book); err != nil {
			return brought{}, err
		}
	}
	return f.bring(ctx, version, "", stated, true)
}
