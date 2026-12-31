package coreapi

// What an upgrade reads before it chooses (spec flow 4, S11): the release the
// lock holds, what the pin's source lists and withdraws now, and the installed
// builds. A release is fetched from the pin's own source, into the releases
// cache and nowhere else, and held to every record the project has of it.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// againLine is what an upgrade that could not read says to do once it can.
const againLine = "and run gragas upgrade again"

// contentHashFlag is the flag a person gives a release's content hash by.
const contentHashFlag = "--content-hash"

// upgradeRead reads what an upgrade chooses and holds its target by: the
// project l, whose lock is not nil, the lock's file, and what the run was
// asked.
type upgradeRead struct {
	// word is the command that reads, "" for upgrade.
	word string
	// line makes the command lines of the plan, nil for none.
	line     LineMaker
	p        port.Ports
	l        project.Loaded
	lock     *model.LockRecord
	lockFile string
	// keep takes the weaker lines open to ask.
	keep *keeping
	ask  ProjectAsk
	// given is the release the command gives, and givenHash the hash of its
	// tree, each "" for none.
	given, givenHash string
	// publishers are the publishers of checks the command says yes to.
	publishers []string
	// packages reads a release from an installed package.
	packages *upgradePackages
	said     sayer // a word of a stop as it may be said, before it is quoted
	// say is a word of the plan as the names list lets it be said.
	say func(string) string
	// stamp is this build's version, and checksums the text of the named file
	// of its sums, nil for none.
	stamp     string
	checksums []byte
	// skips are the pin's skips as a switch leaves them, nil for as they are.
	skips []model.Skip
	// several is the move of one rulebook of several, nil for a pin of one. l
	// is the moved entry's view (Loaded.Of) while the releases are read, and
	// the whole project once the files are made, with at the entry's place.
	several *severalMove
	at      int
	// recordOwed says the record of weaker lines lacks a tool of the lock's
	// release that upgrade can compare, which is work of its own
	recordOwed bool
}

// upgradeSource is what the pin's source says now: the versions it lists, and
// the ones it withdraws; and what this machine kept of it.
type upgradeSource struct {
	versions []string
	list     release.Withdrawn
	kept     machineState
}

// machineState is the project's state file as it was read: what it holds, and
// whether it is this machine's own, which a file git tracks, or one git cannot
// be asked about, is not. file is "" when the command names none.
type machineState struct {
	file string
	held model.ProjectState
	own  bool
}

// moved is the entry of the pin that the move is of.
func (r upgradeRead) moved() model.PinEntry { return r.l.Pin.Entries()[r.at] }

// newest is the highest version the source lists and does not withdraw, ""
// when there is none.
func (s upgradeSource) newest() string {
	return model.Newest(slices.DeleteFunc(slices.Clone(s.versions), func(v string) bool {
		_, out := release.Listed(s.list, v)
		return out
	}))
}

// upgradeGot is what an upgrade read of the two releases: what its plan is
// made from, the waivers and the files aside, the yes to its checks, the
// source's word, and the release the lock holds and the target, read and held.
type upgradeGot struct {
	in       project.UpgradeInput
	code     codeYes
	src      upgradeSource
	from, to pinnedRelease
	// one is the target alone, which to is joined from where the pin lists
	// several.
	one pinnedRelease
	// place is where the target is installed, for the next lock.
	place string
}

func refusedUpgrade(way wayOn, format string, args ...any) error {
	return refusedOver(nil, way, format, args...)
}

// refusedOver is refusedUpgrade with cause as what errors.AsType finds in the
// stop: the release refused that it is over.
func refusedOver(cause error, way wayOn, format string, args ...any) error {
	return &upgradeStop{word: model.Refused, wayOn: way, msg: fmt.Sprintf(format, args...), cause: cause}
}

func notReadyUpgrade(way wayOn, format string, args ...any) error {
	return &upgradeStop{word: model.NotReady, wayOn: way, msg: fmt.Sprintf(format, args...)}
}

// fetched is the release pin names, as read reads it: fetched into the cache
// from the pin's own source, or from an installed package, and held to what pin
// holds. One refused is refused with hint as the way out; one that cannot be
// read is not ready. A stop of read's own stays as it is.
func (r upgradeRead) fetched(ctx context.Context, pin pinned, hint string, read moveReader) (pinnedRelease, error) {
	rs := r.ask.Releases
	rs.Fetch = true
	got, err := read(ctx, r.p, rs, pin)
	if err == nil {
		return got, nil
	}
	if ctx.Err() != nil {
		return pinnedRelease{}, ctx.Err()
	}
	if stop, ok := errors.AsType[*upgradeStop](err); ok {
		return pinnedRelease{}, stop
	}
	why := err.Error()
	if pe, ok := errors.AsType[*ParentError](err); ok && pe.Why != "" {
		why = pe.Why
	}
	what := "release " + pin.version + " of " + pin.rulebook
	if says, asks, ok := NewerEngine(err); ok {
		return pinnedRelease{}, notReadyUpgrade(advise("install gragas "+asks+" or later "+r.again()), "%s: %s", what, says)
	}
	if RefusedRelease(err) {
		hint = wayOut(err, pin, hint)
		if ref, ok := errors.AsType[*release.Refused](err); ok && ref.NotBuilt && ref.Cause != release.FileMissing {
			// the tag states no hash, so a person who has it gives it
			hint += "; if release " + pin.version + " is one, ask for its content hash and give it with " + contentHashFlag
		}
		if ref, ok := errors.AsType[*release.Refused](err); ok && ref.Cause == release.FileChanged && pin.field != r.lockFile+": fingerprint" {
			// it changed in this machine's cache, which is no fault of the release;
			// the lock's release keeps its own way on, over the lock
			hint = "change nothing in the releases cache, " + r.again()
		}
		return pinnedRelease{}, refusedOver(err, advise(hint), "%s: %s", what, why)
	}
	if _, newer := errors.AsType[*contract.NotReady](err); newer {
		return pinnedRelease{}, notReadyUpgrade(advise("install a gragas that reads this release "+r.again()), "%s: %s", what, why)
	}
	next := r.reach()
	if errors.Is(err, port.ErrSourceForm) {
		next = r.correctSource()
	} else if tablesRefused(err) {
		next = r.maintainer("to mend release " + pin.version)
	} else if _, held := errors.AsType[*release.CacheError](err); held {
		next = r.cacheReach()
	}
	return pinnedRelease{}, notReadyUpgrade(advise(next), "%s could not be read: %s", what, why)
}

// unlisted is the pin's source whose versions could not be listed, as err says.
// The mend the adapter gave comes first. An upgrade always lists, so a version
// given is no way round a key that only the agent holds: for an ssh:// source
// that is a clone.
func (r upgradeRead) unlisted(err error) error {
	const what = "the releases of %s could not be listed: %v"
	if errors.Is(err, port.ErrSourceForm) {
		return notReadyUpgrade(advise(r.correctSource()), what, r.l.Pin.Rulebook, err)
	}
	if errors.Is(err, port.ErrListingLate) {
		// a late host is no matter of the agent's key
		return notReadyUpgrade(advise("run "+r.command()+" again; if it ends the same way, see that this machine reaches "+release.Shown(r.said.say(r.l.Pin.Source))+" without a proxy, since gragas uses none"),
			what, r.l.Pin.Rulebook, err)
	}
	if why := UnlistedSSH(r.l.Pin.Source); why != "" {
		mend := ListingMend(err)
		if mend == "" {
			mend = "make " + release.Shown(r.said.say(r.l.Pin.Source)) + " readable from here"
		}
		return notReadyUpgrade(advise(mend+", or, if only your ssh agent holds the key, clone the rulebook's repository and name the clone's folder as "+r.sourceAt()+", "+r.again()),
			what+"; %s", r.l.Pin.Rulebook, err, why)
	}
	return notReadyUpgrade(advise(r.reach()), what, r.l.Pin.Rulebook, err)
}

// holdHint is the way out of a release that is not the one a record holds.
func holdHint(pin pinned) string {
	if pin.field == lockFingerprint {
		// a lock is never edited by hand
		return "put " + projectLockPath + " back as it was committed, or ask the maintainer of " + pin.rulebook + " whether release " + pin.version + " was changed"
	}
	return "hold " + pin.field + " to the content hash the maintainer of " + pin.rulebook + " gives for release " + pin.version
}

// locked is the release the lock holds, read as the lock holds it: to its
// fingerprint and to the digest of each file it names.
func (r upgradeRead) locked(ctx context.Context) (pinnedRelease, error) {
	version := r.lock.ReleaseVersion()
	pin := pinned{role: "release", rulebook: r.l.Pin.Rulebook, version: version, source: r.l.Pin.Source,
		hash: r.lock.First().Fingerprint, field: r.lockFile + ": fingerprint", commit: r.lock.First().Commit, marked: r.l.Pin.Private}
	got, err := r.fetched(ctx, pin, "put "+r.lockFile+" back as it was committed, or "+r.maintainer("whether release "+version+" was changed"), r.packages.ofLock)
	if err != nil {
		return pinnedRelease{}, err
	}
	if err := heldToLock(r.p.Tree, r.lock)(got.held.Root, model.TreeSum{}); err != nil {
		return pinnedRelease{}, refusedUpgrade(toType(statusLine), "release %s of %s is not held to the lock %s: %v", version, pin.rulebook, r.lockFile, err)
	}
	return got, nil
}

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
// fetched, each is held back.
func (r upgradeRead) shownReasons(ctx context.Context, list release.Withdrawn) release.Withdrawn {
	if r.l.Pin.Private || len(list.Entries) == 0 {
		return list
	}
	pin := pinned{role: "release", rulebook: r.l.Pin.Rulebook, version: r.lock.First().Version, source: r.l.Pin.Source,
		hash: r.lock.First().Fingerprint, field: r.lockFile + ": fingerprint", commit: r.lock.First().Commit}
	if got, err := r.fetched(ctx, pin, "", r.packages.ofLock); err == nil && !got.book().Identity.Private {
		return list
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
