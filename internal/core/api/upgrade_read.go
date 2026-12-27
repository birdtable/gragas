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
	"github.com/birdtable/gragas/internal/core/plugins"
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
	// line makes the command lines of the plan, nil for none.
	line     LineMaker
	p        port.Ports
	l        project.Loaded
	lock     *model.LockRecord
	lockFile string
	ask      ProjectAsk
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
// source's word, and the target, read and held.
type upgradeGot struct {
	in   project.UpgradeInput
	code codeYes
	src  upgradeSource
	to   pinnedRelease
	// place is where the target is installed, for the next lock.
	place string
}

// installedBuild is one installed build of the release: the folder it lies in,
// relative to the project's root, and its version.
type installedBuild struct{ at, version string }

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
		return pinnedRelease{}, notReadyUpgrade(advise("install gragas "+asks+" or later "+againLine), "%s: %s", what, says)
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
			hint = "change nothing in the releases cache, " + againLine
		}
		return pinnedRelease{}, refusedOver(err, advise(hint), "%s: %s", what, why)
	}
	if _, newer := errors.AsType[*contract.NotReady](err); newer {
		return pinnedRelease{}, notReadyUpgrade(advise("install a gragas that reads this release "+againLine), "%s: %s", what, why)
	}
	next := r.reach()
	if errors.Is(err, port.ErrSourceForm) {
		next = r.correctSource()
	} else if tablesRefused(err) {
		next = r.maintainer("to mend release " + pin.version)
	} else if _, held := errors.AsType[*release.CacheError](err); held {
		next = cacheReach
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
	if why := UnlistedSSH(r.l.Pin.Source); why != "" {
		mend := ListingMend(err)
		if mend == "" {
			mend = "make " + release.Shown(r.said.say(r.l.Pin.Source)) + " readable from here"
		}
		return notReadyUpgrade(advise(mend+", or, if only your ssh agent holds the key, clone the rulebook's repository and name the clone's folder as source in "+r.l.PinPath+", "+againLine),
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
		hash: r.lock.Fingerprint, field: r.lockFile + ": fingerprint", commit: r.lock.Commit}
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
		return upgradeSource{}, notReadyUpgrade(advise("install a gragas that reads this list "+againLine), "the withdrawn list of %s: %s", r.l.Pin.Rulebook, newer.Msg)
	}
	if err != nil {
		return upgradeSource{}, notReadyUpgrade(advise(r.reach()), "the withdrawn list of %s could not be read: %v", r.l.Pin.Rulebook, err)
	}
	if read.Cached {
		return upgradeSource{}, notReadyUpgrade(advise(r.reach()), "the source of %s could not be reached, and a withdrawn list kept from an earlier fetch does not say what is withdrawn today", r.l.Pin.Rulebook)
	}
	return upgradeSource{versions: versions, list: read.List, kept: kept}, nil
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

// installed are the installed builds of the release, found where the tools'
// plugins say one lies, old the release the lock holds: none when the project
// installs none. Every build is at one version, or the project has not settled
// which release it is moving to.
func (r upgradeRead) installed(ctx context.Context, old pinnedRelease) ([]installedBuild, error) {
	locates, err := installLocates(ctx, atRelease(r.p.Tree, old.held.Root, &old), r.ask.Plugins, old.book.Identity.Tested)
	if err != nil {
		if _, byPlugin := PluginNext(err); byPlugin || ctx.Err() != nil {
			return nil, err
		}
		return nil, notReadyUpgrade(toType("gragas plugin list"), "whether a build of %s is installed is not known: %v", r.l.Pin.Rulebook, err)
	}
	repo, err := r.p.Tree.FS(r.l.Root)
	if err != nil {
		return nil, fmt.Errorf("read the project %s: %w", r.l.Root, err)
	}
	units, _, _, err := projectUnits(ctx, r.p, repo, r.l, r.ask, nil)
	if err != nil {
		return nil, projectNotReady(err)
	}
	copies, refused := installedCopies(r.p.Tree, r.l.Root, units, locates)
	if len(refused) > 0 {
		return nil, refusedUpgrade(advise("install the release again with the project's package manager "+againLine), "%s", refused[0].Msg)
	}
	var out []installedBuild
	for _, c := range copies {
		version, err := plugins.BuildVersion(r.p.Tree, c.dir, c.name, c.npm)
		if err != nil {
			return nil, refusedUpgrade(advise("install the release again with the project's package manager "+againLine), "the installed build %s gives no version: %v", c.at, err)
		}
		out = append(out, installedBuild{c.at, version})
		if version != out[0].version {
			return nil, refusedUpgrade(advise("install the release at one version with the project's package manager "+againLine),
				"release %s is installed at %s, and release %s at %s: an upgrade moves the project to one release", out[0].version, out[0].at, version, c.at)
		}
	}
	return out, nil
}
