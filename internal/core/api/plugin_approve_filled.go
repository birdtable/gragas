package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// filledCopySaid is what an approval says of a copy no fetch brought.
const filledCopySaid = "from an installed package, and the tag of its source states this content hash"

// unconfirmedCopy is a release that is here only as an installed package gave
// it, and whose source did not say that it is the release: not ready, since a
// fetch or a later ask can still show it.
type unconfirmedCopy struct {
	version string
	err     error
}

func (e *unconfirmedCopy) Error() string {
	return "release " + e.version + " is here only as an installed package gave it, and its source did not confirm it, so no plugin of it is shown: " + e.err.Error()
}

// Unwrap is ErrNotReady alone: the cause is said, and is not to be taken for a
// release that is not in the cache.
func (*unconfirmedCopy) Unwrap() error { return ErrNotReady }

// next is what to do about it, in words: each of these reads the release from
// its source and not from the package.
func (*unconfirmedCopy) next() string {
	return "let the source be reached, or fetch the release from it: with gragas fetch --apply where the project's lock holds it, else with the plan of gragas init without --installed, or of gragas upgrade, given the same --content-hash"
}

// filledCopy is the release pin names as an install filled it, held to pin's
// hash, and only once the tag of its version states that same hash. The hash
// alone proves which bytes these are, and not that the source released them.
// The tag is asked by the name the copy's own rulebook.json gives. A cache with
// no such copy is port.ErrNotFetched. Nothing is kept of the answer.
func filledCopy(ctx context.Context, p port.Ports, rs Releases, pin pinned) (release.Fetched, error) {
	want := pin.want()
	want.NeedHash = true
	// The hash is the typed one. The tag is asked below, before anything of the
	// copy is shown, so no package is named here to fill one.
	copied, err := lookedUp(ctx, p, want, "", "")
	if err != nil {
		return release.Fetched{}, err
	}
	pin.through = copyOf{Medium: p.Medium, copied: copied}
	got, err := heldCopy(ctx, p, rs, pin)
	if err != nil {
		return release.Fetched{}, err
	}
	table, err := listedFile(p.Tree, got, release.RulebookTable, "its tag cannot be asked for")
	if err != nil {
		return release.Fetched{}, err
	}
	name, err := release.TableName(table)
	if err != nil {
		return release.Fetched{}, fmt.Errorf("read the name of the release: %w", err)
	}
	want.Name = name
	if err := confirmedCopy(ctx, p.Medium, want); err != nil {
		return release.Fetched{}, err
	}
	return got, nil
}

// confirmedCopy is nil once the tag of want states want's hash. A refusal is
// said in words of its own, since the tag's and the copy's names are texts no
// one has judged.
func confirmedCopy(ctx context.Context, medium port.Medium, want release.Want) error {
	_, err := release.ConfirmTag(ctx, medium, want)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("ask for the tag of the release: %w", err)
	}
	ref, refused := errors.AsType[*release.Refused](err)
	switch {
	case refused && ref.Cause == release.HashMismatch:
		return fmt.Errorf("%w: the tag of release %s states another content hash than --content-hash gives", ErrReleaseNamed, want.Version)
	case refused:
		return fmt.Errorf("%w: the tag of release %s is not this release's: its message can't be read, or names another rulebook or version than the copy an installed package gave", ErrReleaseNamed, want.Version)
	}
	return &unconfirmedCopy{version: want.Version, err: err}
}

// sayCopy puts what the approval says of the copy into each of shown.
func sayCopy(shown []model.PluginApproval, filled bool) {
	if !filled {
		return
	}
	for i := range shown {
		shown[i].Copy = filledCopySaid
	}
}
