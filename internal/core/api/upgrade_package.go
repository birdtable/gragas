package coreapi

// How an upgrade reads its two releases where the project's package manager
// installed them. The copy fetched from the source comes first for both. Without
// one, the release the lock holds is read from the copy an install filled, once
// its own tag states the lock's fingerprint; and the target is read from the
// installed build, once the target's own tag states a fingerprint. Each release
// is held by its own tag, so an upgrade asks for two at most.

import (
	"context"
	"errors"
	"sync"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// fetchLine is the line that reads the lock's release from its source.
const fetchLine = "gragas fetch --apply"

// upgradePackages is what the source said, in one run of an upgrade, of the
// releases read from installed packages. The run reads the project again under
// the lock, and asks for no tag twice.
type upgradePackages struct {
	// to asks for the target, which no lock holds yet.
	to InitPackage

	mu   sync.Mutex
	told map[tagAsk]tagConfirmed
}

// tagConfirmed is what release.ConfirmTag answered.
type tagConfirmed struct {
	info model.TagInfo
	err  error
}

// confirmed is release.ConfirmTag of want, asked once. One the caller's own end
// cut short is not kept.
func (u *upgradePackages) confirmed(ctx context.Context, medium port.Medium, want release.Want) (model.TagInfo, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	ask := tagAsk{want.Source, want.Name, want.Version, want.ContentHash}
	if told, ok := u.told[ask]; ok {
		return told.info, told.err
	}
	var told tagConfirmed
	told.info, told.err = release.ConfirmTag(ctx, medium, want)
	if ctx.Err() != nil {
		return model.TagInfo{}, ctx.Err()
	}
	if u.told == nil {
		u.told = map[tagAsk]tagConfirmed{}
	}
	u.told[ask] = told
	return told.info, told.err
}

// moveReader reads the release pin names, as readPinned does.
type moveReader func(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error)

// unfetched is whether the releases cache has no fetched copy of the release pin
// names, so that a package may stand in for it. A changed copy is there, and
// readPinned refuses it.
func unfetched(ctx context.Context, p port.Ports, rs Releases, pin pinned) bool {
	if rs.Cache == "" || pin.formRefused(rs.Again) != nil {
		return false
	}
	want := pin.want()
	_, err := p.Medium.Held(ctx, want.Source, want.Version)
	return errors.Is(err, port.ErrNotFetched)
}

// ofLock reads the release the lock holds: from the copy an install filled where
// nothing was fetched, and from the source only where there is no such copy
// either. Once there is one, nothing it ends on leads to the source.
func (u *upgradePackages) ofLock(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
	pin.say = rs.Say
	if !unfetched(ctx, p, rs, pin) {
		return readPinned(ctx, p, rs, pin)
	}
	want := pin.want()
	want.NeedHash = true
	// The hash is the lock's. The tag confirms it below, before the copy is
	// read, so no package is named here to fill one.
	filled, err := lookedUp(ctx, p, want, "", "")
	if errors.Is(err, port.ErrNotFetched) {
		return readPinned(ctx, p, rs, pin)
	}
	if err != nil {
		return pinnedRelease{}, pin.unread(err, rs.Again)
	}
	filled.Info, err = u.confirmed(ctx, p.Medium, want)
	if silent, ok := errors.AsType[*release.NotReady](err); ok && silent.What == "fingerprint" {
		return pinnedRelease{}, notReadyUpgrade(toType(fetchLine), "release %s of %s is here only as an installed package gave it, and %v", pin.version, pin.rulebook, err)
	}
	if err != nil {
		return pinnedRelease{}, pin.unread(err, rs.Again)
	}
	return readCopy(ctx, p, rs, pin, filled, toType(fetchLine))
}

// target is the reader of the release an upgrade moves to, installed at at in
// the project root, "" for not installed. Where the target's tag states no
// fingerprint the package is not read, and the release is fetched. Once it
// states one, a package that is not that release ends the run.
func (u *upgradePackages) target(root model.Root, at string) moveReader {
	u.to.Root = root
	return func(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
		pin.say = rs.Say
		if at == "" || !unfetched(ctx, p, rs, pin) {
			return readPinned(ctx, p, rs, pin)
		}
		want := pin.want()
		vouch, err := u.to.vouched(ctx, p.Medium, want)
		if err != nil {
			return pinnedRelease{}, pin.unread(err, rs.Again)
		}
		if vouch.Hash == "" {
			return readPinned(ctx, p, rs, pin)
		}
		want.ContentHash, want.NeedHash = vouch.Hash, true
		copied, err := u.to.copied(ctx, p, want, at)
		if ref, ok := errors.AsType[*release.Refusal](err); ok {
			return pinnedRelease{}, refusedUpgrade(installAgain(pin.version), "%s", ref.Msg)
		}
		if err != nil {
			return pinnedRelease{}, err
		}
		pin.hash, copied.Info = vouch.Hash, vouch.Tag
		return readCopy(ctx, p, rs, pin, copied, advise("take the folder filled out of the releases cache, "+againLine))
	}
}

// installAgain is the way on where the installed package is not release version.
func installAgain(version string) wayOn {
	return advise("install release " + version + " again with the project's package manager " + againLine)
}

// readCopy is readPinned over the one copy a tag vouched for, that tag its Info,
// with nothing fetched. A copy whose files are not the release's is refused with
// the way on way, since asking for the release again finds the same copy.
func readCopy(ctx context.Context, p port.Ports, rs Releases, pin pinned, copied model.Placed, way wayOn) (pinnedRelease, error) {
	pin.through = copyOf{Medium: p.Medium, copied: copied}
	rs.Fetch = false
	got, err := readPinned(ctx, p, rs, pin)
	if ref, ok := errors.AsType[*release.Refused](err); ok && (ref.Cause == release.HashMismatch || ref.Cause == release.FileChanged) {
		return pinnedRelease{}, refusedOver(err, way, "the copy of release %s of %s that an installed package filled was changed: %v", pin.version, pin.rulebook, ref)
	}
	return got, err
}

// buildSaid is what the plan adds of an installed build of the target: that the
// release was read from it, or that it was not, since no tag states the
// target's fingerprint; "" for none, and for a release that was fetched.
func buildSaid(builds []installedBuild, got release.Fetched, rulebook, version string) string {
	if len(builds) == 0 {
		return ""
	}
	at := copyPath(builds[0].at)
	if got.Filled {
		return "; it was read as the installed package at " + at + " holds it, and not fetched"
	}
	if stated, err := release.TagStates(got.Tag, rulebook, version); err == nil && stated == got.Hash {
		return ""
	}
	return "; the installed package at " + at + " was not read for it, since no tag of its source states its fingerprint; it was compared whole with the release that was fetched, and the lock names its place"
}

// buildPlace is the place the next lock names: the first installed build's, each
// of which was held to the target and the first whole, else was, the place the lock named.
func buildPlace(builds []installedBuild, was string) string {
	if len(builds) == 0 {
		return was
	}
	return builds[0].at
}
