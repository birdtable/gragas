package coreapi

// The release a move of a rulebook's base goes to, its source's withdrawn list,
// and how a release that was not read ends the run.

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// baseTarget is the release a move goes to: given, else the newest the base's
// source lists that is not withdrawn. One that is not after pin's ends the run.
func baseTarget(ctx context.Context, p port.Ports, given string, pin pinned, list release.Withdrawn, say func(string) string) (string, error) {
	source := pin.want().Source
	to := given
	if to == "" {
		versions, _, err := p.Medium.Versions(ctx, source)
		if err != nil {
			return "", notReadyUpgrade(advise("run again once the source can be reached"), "the releases of the base %s could not be listed: %v", say(pin.rulebook), err)
		}
		to = model.Newest(slices.DeleteFunc(versions, func(v string) bool {
			_, out := release.Listed(list, v)
			return out
		}))
		if to == "" || model.CompareVersions(to, pin.version) <= 0 {
			return "", &upToDate{said: func(func(string) string) string {
				msg := "the base " + say(pin.rulebook) + " is at release " + say(pin.version) + ", and its source lists none newer that is not withdrawn: nothing to upgrade"
				if e, out := release.Listed(list, pin.version); out {
					msg += "; release " + say(pin.version) + " is withdrawn, " + release.Shown(say(e.Reason))
				}
				return msg
			}}
		}
	}
	switch {
	case !versionText(to):
		return "", refusedUpgrade(advise("give a release as --to 1.2.0"), "%s is not a release", say(to))
	case to == pin.version:
		return "", &upToDate{said: func(func(string) string) string {
			return "the base is at release " + say(to) + " already: nothing to upgrade"
		}}
	case model.CompareVersions(to, pin.version) < 0:
		return "", refusedUpgrade(advise("give a release after "+pin.version), "release %s is older than %s, the release the rulebook stands on", say(to), say(pin.version))
	}

	return to, nil
}

// readNewBase is release to of pin's base, held to the fingerprint given. With
// none given, readPinned fetches it and says the fingerprint it has: plan reads
// it under that one, and upgrade is refused with it.
func readNewBase(ctx context.Context, p port.Ports, pin pinned, to string, ua BaseUpgradeAsk, say func(string) string) (pinned, pinnedRelease, error) {
	next := pin
	next.version, next.hash = to, ua.ContentHash
	rs := ua.Releases
	if next.hash == "" {
		_, err := readSaid(ctx, p, rs, next)
		unheld, ok := errors.AsType[*ParentError](err)
		if !ok || unheld.said == "" {
			return next, pinnedRelease{}, baseMoveUnread(ctx, err, next, readAgain(next.version))
		}
		if !ua.Look {
			return next, pinnedRelease{}, refusedUpgrade(toType(ua.typed()+" --to "+to+" --content-hash "+unheld.said),
				"release %s of the base %s has %s: give it with --content-hash once you know it is the release meant; %s shows what it brings", say(to), say(pin.rulebook), unheld.said, ua.planTyped())
		}
		next.hash = unheld.said
	}
	got, err := readPinned(ctx, p, rs, next)
	if err != nil {
		return next, got, baseMoveUnread(ctx, err, next, "give --content-hash the fingerprint the base's maintainer gives for release "+to)
	}
	return next, got, nil
}

// baseMoveUnread is release pin names not read, as a move ends on it: refused
// where the release is refused, not ready otherwise. fingerprint is the way out
// where the fingerprint is what is wrong or missing, and only there is it said.
func baseMoveUnread(ctx context.Context, err error, pin pinned, fingerprint string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	hint := readAgain(pin.version)
	r, refused := errors.AsType[*release.Refused](err)
	if refused {
		switch r.Cause {
		case release.HashEmpty, release.HashForm, release.HashMismatch:
			hint = fingerprint
		default:
			hint = wayOut(err, pin, "pin another release of "+pin.rulebook+", or ask its maintainer")
		}
	}
	if RefusedRelease(err) {
		return refusedOver(err, advise(hint), "%s", err.Error())
	}
	return notReadyUpgrade(advise(hint), "%s", err.Error())
}

// readAgain is the way on where only a later read of release version helps.
func readAgain(version string) string {
	return "run again once release " + version + " of the base can be read"
}

// baseMoveList is the withdrawn list of the base's source, read live and held to
// what the state file last kept of it. It writes nothing.
func baseMoveList(ctx context.Context, p port.Ports, ua BaseUpgradeAsk, source string) (release.Withdrawn, error) {
	var held model.ProjectState
	if ua.State != "" {
		var err error
		if held, _, err = heldState(p.Tree, ua.Root, ua.State); err != nil {
			return release.Withdrawn{}, err
		}
	}
	read, err := release.ReadWithdrawn(ctx, p.Medium, source, held.List(source))
	if refused, ok := errors.AsType[*release.Refused](err); ok {
		return release.Withdrawn{}, refusedOver(refused, advise("ask the base's maintainer to mend "+release.WithdrawnPath), "the withdrawn list of the base is refused: %s", refused.Msg)
	}
	if err != nil || read.Cached {
		return release.Withdrawn{}, notReadyUpgrade(advise("run again once the source can be reached"), "what the base's source withdraws today could not be read")
	}
	return read.List, nil
}
