package coreapi

import (
	"context"
	"errors"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// source reads what the pin's source lists and withdraws, live: a list the
// cache kept may be older than a withdrawal, so a source out of reach is not
// ready, whichever way the target is chosen.
func (r upgradeRead) source(ctx context.Context) (upgradeSource, error) {
	from := r.l.Pin.Source
	kept, err := r.kept(ctx)
	if err != nil {
		return upgradeSource{}, err
	}
	list := model.WithdrawnList{}
	if kept.own {
		list = kept.held.List(from)
	}
	versions, _, err := r.p.Medium.Versions(ctx, from)
	if ctx.Err() != nil {
		return upgradeSource{}, ctx.Err()
	}
	if err != nil {
		return upgradeSource{}, r.unlisted(err)
	}
	read, err := release.ReadWithdrawn(ctx, r.p.Medium, from, list)
	if ctx.Err() != nil {
		return upgradeSource{}, ctx.Err()
	}
	if refused, ok := errors.AsType[*release.Refused](err); ok {
		msg := refused.Msg
		if say := r.ask.Releases.Say; say != nil {
			if said, whole := refused.Masked(say); whole {
				msg = said
			}
		}
		return upgradeSource{}, refusedOver(refused, advise(r.maintainer("to mend "+release.WithdrawnPath)), "the withdrawn list of %s is refused: %s", r.l.Pin.Rulebook, msg)
	}
	if newer, ok := errors.AsType[*release.NotReady](err); ok {
		return upgradeSource{}, notReadyUpgrade(advise("install a gragas that reads this list "+r.again()), "the withdrawn list of %s: %s", r.l.Pin.Rulebook, newer.Msg)
	}
	if err != nil {
		return upgradeSource{}, notReadyUpgrade(advise(r.reach()), "the withdrawn list of %s could not be read: %v", r.l.Pin.Rulebook, err)
	}
	if read.Cached {
		return upgradeSource{}, notReadyUpgrade(advise(r.reach()), "the source of %s %s, and a withdrawn list kept from an earlier fetch does not say what is withdrawn today", r.l.Pin.Rulebook, read.Unread)
	}
	return upgradeSource{versions: versions, list: r.shownReasons(ctx, read.List), kept: kept}, nil
}

// shownReasons is list as the project may be told it: the reason of a
// withdrawal is a text of the rulebook. Where the pin does not say private and
// the release the lock holds is private, or cannot be read or
// fetched, each is held back. At a switch that release is of the rulebook left
// and says nothing of the target's, so nothing is asked and each is held back.
func (r upgradeRead) shownReasons(ctx context.Context, list release.Withdrawn) release.Withdrawn {
	if r.l.Pin.Private || len(list.Entries) == 0 {
		return list
	}
	if r.word != switchWord {
		if got, err := r.fetched(ctx, r.lockedPin(), r.unlockedWay(), r.packages.ofLock); err == nil && !got.book().Identity.Private {
			return list
		}
	}
	list.Entries = slices.Clone(list.Entries)
	for i := range list.Entries {
		list.Entries[i].Reason = model.HeldText
	}
	return list
}

// kept is what this machine last read of the pin's source, which the source's
// list must still hold (A9). A state file that is not this machine's own holds
// nothing against the source, and is not written.
func (r upgradeRead) kept(ctx context.Context) (machineState, error) {
	if r.ask.Files.State == "" {
		return machineState{}, nil
	}
	file := path.Join(r.l.Folder, r.ask.Files.State)
	held, _, err := heldState(r.p.Tree, r.l.Root, file)
	if err != nil {
		return machineState{}, err
	}
	tracked, err := trackedAt(ctx, r.l.Root, file, r.ask.OpenHistory)
	return machineState{file: file, held: held, own: notOwn(file, tracked, err) == ""}, nil
}
