package coreapi

// The base a release is made over: the one release rulebook.json names, held
// to the fingerprint it gives. No layer below it is fetched: what its release
// holds is whole.

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// basePin is the base b's rulebook.json names.
func basePin(b model.Book) (pinned, bool) {
	at := b.Identity.Base
	if at == nil {
		return pinned{}, false
	}
	return pinned{role: "base", rulebook: at.Name, version: at.Version, source: at.Source, hash: string(at.Fingerprint),
		field: format.RulebookFile + ": base.fingerprint"}, true
}

// readBase is the release of the base b names, nil when it names none. With no
// fingerprint a run that fetches is refused with the one the release has, to
// be written in by whoever knows it is the release meant.
func readBase(ctx context.Context, p port.Ports, rs Releases, b model.Book) (*pinnedRelease, error) {
	pin, ok := basePin(b)
	if !ok {
		return nil, nil
	}
	got, err := readSaid(ctx, p, rs, pin)
	if err != nil {
		return nil, err
	}
	return &got, nil
}

// readSaid is the release pin names, read as readPinned reads it, except that
// a pin with no fingerprint is refused by a run that fetches with the one the
// release has.
func readSaid(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
	if pin.hash == "" && rs.Fetch && rs.Cache != "" && versionText(pin.version) {
		want := pin.want()
		want.NeedHash = false
		got, err := release.Fetch(ctx, port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, rs.Cache, want, nil)
		if err != nil {
			return pinnedRelease{}, pin.unread(err, rs.Again)
		}
		return pinnedRelease{}, &ParentError{Msg: fmt.Sprintf("%s is empty: release %s of %s from %s has %s. Write it in once you know it is the release meant", pin.field, pin.version, pin.rulebook, want.Source, got.Hash)}
	}
	return readPinned(ctx, p, rs, pin)
}
