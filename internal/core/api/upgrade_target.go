package coreapi

// The release an upgrade moves a project to (spec flow 4, S11), and how it is
// held before it is planned. The target is the version of the installed build,
// else the one given on the command, else the pin's own when somebody moved it
// ahead of the lock, else the newest the pin's source lists and does not
// withdraw. Both releases are read from that source, into the releases cache
// and nowhere else, and each is held to every record the project has of it.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// againLine is what an upgrade that could not read says to do once it can.
const againLine = "and run gragas upgrade again"

// upgradeRead reads what an upgrade chooses and holds its target by: the
// project l, whose lock is not nil, the lock's file, and what the run was
// asked.
type upgradeRead struct {
	p        port.Ports
	l        project.Loaded
	lock     *model.LockRecord
	lockFile string
	ask      ProjectAsk
	given    string
}

// upgradeSource is what the pin's source says now: the versions it lists, and
// the ones it withdraws.
type upgradeSource struct {
	versions []string
	list     release.Withdrawn
}

// newest is the highest version the source lists and does not withdraw, ""
// when there is none.
func (s upgradeSource) newest() string {
	return model.Newest(slices.DeleteFunc(slices.Clone(s.versions), func(v string) bool {
		_, out := release.Listed(s.list, v)
		return out
	}))
}

// installedBuild is one installed build of the release: the folder it lies in,
// relative to the project's root, and its version.
type installedBuild struct{ at, version string }

// upgradeTarget is the release chosen, and how, in the plan's words.
type upgradeTarget struct {
	version, how string
	// installed says the target is the version of an installed build.
	installed bool
}

func refusedUpgrade(hint, format string, args ...any) error {
	return &upgradeStop{word: model.Refused, hint: hint, msg: fmt.Sprintf(format, args...)}
}

func notReadyUpgrade(hint, format string, args ...any) error {
	return &upgradeStop{word: model.NotReady, hint: hint, msg: fmt.Sprintf(format, args...)}
}

// upgradable is nil when the project l, with lock in file, can be upgraded as
// far as its own files say: upToDate when the pin names a folder, and a stop
// when there is no lock, the lock names another rulebook or no release's
// version, the version given is none, or, with none given, the pin was put
// back behind the lock.
func upgradable(l project.Loaded, lock *model.LockRecord, file, given string) error {
	switch {
	case l.Pin.Version == "":
		return &upToDate{msg: l.PinPath + " names the rulebook's folder " + l.Pin.Source + ", read as it stands: there is no release to upgrade"}
	case lock == nil:
		return notReadyUpgrade(project.InitLine, "no %s beside %s: the project holds no release to upgrade from", file, l.PinPath)
	case lock.Release != "" && lock.Release != l.Pin.Rulebook:
		return refusedUpgrade(statusLine, "%s holds the rulebook %s, and %s names %s: moving to another rulebook is a switch, not an upgrade", file, lock.Release, l.PinPath, l.Pin.Rulebook)
	case !versionText(lock.ReleaseVersion()):
		return refusedUpgrade(statusLine, "%s holds release %s of %s, which is not the version of a release a source lists", file, lock.ReleaseVersion(), l.Pin.Rulebook)
	case given != "" && !versionText(given):
		return refusedUpgrade("name the release to upgrade to by its version, as 1.2.0", "the command gives the release %q, which is not a version", given)
	case given == "" && model.CompareVersions(l.Pin.Version, lock.ReleaseVersion()) < 0:
		return olderTarget(l, l.Pin.Version, "the release "+l.PinPath+" names", lock.ReleaseVersion(), file)
	}
	return nil
}

// olderTarget is the stop of a target older than the release the lock in file
// holds.
func olderTarget(l project.Loaded, to, how, from, file string) error {
	return refusedUpgrade(statusLine, "release %s of %s, %s, is older than %s, which %s holds: an upgrade moves a project forward", to, l.Pin.Rulebook, how, from, file)
}

// fetched is the release pin names, fetched into the cache from the pin's own
// source and held to what pin holds. One refused is refused with hint as the
// way out; one that cannot be read is not ready.
func (r upgradeRead) fetched(ctx context.Context, pin pinned, hint string) (pinnedRelease, error) {
	rs := r.ask.Releases
	rs.Fetch = true
	got, err := readPinned(ctx, r.p, rs, pin)
	if err == nil {
		return got, nil
	}
	if ctx.Err() != nil {
		return pinnedRelease{}, ctx.Err()
	}
	why := err.Error()
	if pe, ok := errors.AsType[*ParentError](err); ok && pe.Why != "" {
		why = pe.Why
	}
	what := "release " + pin.version + " of " + pin.rulebook
	if RefusedRelease(err) {
		return pinnedRelease{}, refusedUpgrade(hint, "%s: %s", what, why)
	}
	if _, newer := errors.AsType[*contract.NotReady](err); newer {
		return pinnedRelease{}, notReadyUpgrade("install a gragas that reads this release "+againLine, "%s: %s", what, why)
	}
	return pinnedRelease{}, notReadyUpgrade(r.reach(), "%s could not be read: %s", what, why)
}

func (r upgradeRead) reach() string {
	return "make " + release.Shown(r.l.Pin.Source) + " readable from here " + againLine
}

// maintainer is the way out of a fault only the rulebook's maintainer mends.
func (r upgradeRead) maintainer(what string) string {
	return "ask the maintainer of " + r.l.Pin.Rulebook + " " + what
}

// holdHint is the way out of a release that is not the one a record holds.
func holdHint(pin pinned) string {
	return "hold " + pin.field + " to the content hash the maintainer of " + pin.rulebook + " gives for release " + pin.version
}

// locked is the release the lock holds, read as the lock holds it: to its
// fingerprint and to the digest of each file it names. A pin that names the
// same release holds it too, so the two records must agree.
func (r upgradeRead) locked(ctx context.Context) (pinnedRelease, error) {
	version := r.lock.ReleaseVersion()
	pin := pinned{role: "release", rulebook: r.l.Pin.Rulebook, version: version, source: r.l.Pin.Source,
		hash: r.lock.Fingerprint, field: r.lockFile + ": fingerprint", commit: r.lock.Commit}
	got, err := r.fetched(ctx, pin, "put "+r.lockFile+" back as it was committed, or "+r.maintainer("whether release "+version+" was changed"))
	if err != nil {
		return pinnedRelease{}, err
	}
	if err := heldToLock(r.p.Tree, r.lock)(got.held.Root); err != nil {
		return pinnedRelease{}, refusedUpgrade(statusLine, "release %s of %s is not held to the lock %s: %v", version, pin.rulebook, r.lockFile, err)
	}
	if r.l.Pin.Version == version && r.l.Pin.ContentHash != r.lock.Fingerprint {
		return pinnedRelease{}, refusedUpgrade(statusLine, "%s holds release %s to %s, and %s holds it to %s: one release has one fingerprint",
			r.l.PinPath, version, r.l.Pin.ContentHash, r.lockFile, r.lock.Fingerprint)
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
	versions, _, err := r.p.Medium.Versions(ctx, from)
	if ctx.Err() != nil {
		return upgradeSource{}, ctx.Err()
	}
	if err != nil {
		return upgradeSource{}, notReadyUpgrade(r.reach(), "the releases of %s could not be listed: %v", r.l.Pin.Rulebook, err)
	}
	read, err := release.ReadWithdrawn(ctx, r.p.Medium, from, kept)
	if ctx.Err() != nil {
		return upgradeSource{}, ctx.Err()
	}
	if refused, ok := errors.AsType[*release.Refused](err); ok {
		return upgradeSource{}, refusedUpgrade(r.maintainer("to mend "+release.WithdrawnPath), "the withdrawn list of %s is refused: %s", r.l.Pin.Rulebook, refused.Msg)
	}
	if newer, ok := errors.AsType[*release.NotReady](err); ok {
		return upgradeSource{}, notReadyUpgrade("install a gragas that reads this list "+againLine, "the withdrawn list of %s: %s", r.l.Pin.Rulebook, newer.Msg)
	}
	if err != nil {
		return upgradeSource{}, notReadyUpgrade(r.reach(), "the withdrawn list of %s could not be read: %v", r.l.Pin.Rulebook, err)
	}
	if read.Cached {
		return upgradeSource{}, notReadyUpgrade(r.reach(), "the source of %s could not be reached, and a withdrawn list kept from an earlier fetch does not say what is withdrawn today", r.l.Pin.Rulebook)
	}
	return upgradeSource{versions: versions, list: read.List}, nil
}

// kept is the withdrawn list of the pin's source as this machine last read it,
// which the source's list must still hold (A9). A state file that is not this
// machine's own holds nothing against the source.
func (r upgradeRead) kept(ctx context.Context) (model.WithdrawnList, error) {
	if r.ask.Files.State == "" {
		return model.WithdrawnList{}, nil
	}
	file := path.Join(r.l.Folder, r.ask.Files.State)
	held, there, err := heldState(r.p.Tree, r.l.Root, file)
	if err != nil || !there {
		return model.WithdrawnList{}, err
	}
	tracked, err := trackedAt(ctx, r.l.Root, file, r.ask.OpenHistory)
	if notOwn(file, tracked, err) != "" {
		return model.WithdrawnList{}, nil
	}
	return held.List(r.l.Pin.Source), nil
}

// installed are the installed builds of the release, found where the tools'
// plugins say one lies, old the release the lock holds: none when the project
// installs none. Every build is at one version, or the project has not settled
// which release it is moving to.
func (r upgradeRead) installed(ctx context.Context, old pinnedRelease) ([]installedBuild, error) {
	locates, err := installLocates(ctx, r.p.Tree, old.held.Root, r.ask.Plugins, bundleBook(old.doc).Identity.Tested)
	if err != nil {
		if _, byPlugin := PluginNext(err); byPlugin || ctx.Err() != nil {
			return nil, err
		}
		return nil, notReadyUpgrade("gragas plugin list", "whether a build of %s is installed is not known: %v", r.l.Pin.Rulebook, err)
	}
	repo, err := r.p.Tree.FS(r.l.Root)
	if err != nil {
		return nil, fmt.Errorf("read the project %s: %w", r.l.Root, err)
	}
	units, _, err := projectUnits(ctx, r.p.Tree, repo, r.l, r.ask)
	if err != nil {
		return nil, projectNotReady(err)
	}
	copies, refused := installedCopies(r.p.Tree, r.l.Root, units, locates)
	if len(refused) > 0 {
		return nil, refusedUpgrade("install the release again with the project's package manager "+againLine, "%s", refused[0].Msg)
	}
	var out []installedBuild
	for _, c := range copies {
		version, err := plugins.BuildVersion(r.p.Tree, c.dir, c.name, c.npm)
		if err != nil {
			return nil, refusedUpgrade("install the release again with the project's package manager "+againLine, "the installed build %s gives no version: %v", c.at, err)
		}
		out = append(out, installedBuild{c.at, version})
		if version != out[0].version {
			return nil, refusedUpgrade("install the release at one version with the project's package manager "+againLine,
				"release %s is installed at %s, and release %s at %s: an upgrade moves the project to one release", out[0].version, out[0].at, version, c.at)
		}
	}
	return out, nil
}

// choose is the target: the installed build's version, the one given, the
// pin's when it is ahead of the lock, or the newest the source lists. An
// installed build at another version than the one somebody chose is refused,
// naming both: the engine installs nothing. The newest is never planned past a
// choice, and one that is not newer than the lock is nothing to upgrade.
func (r upgradeRead) choose(builds []installedBuild, src upgradeSource) (upgradeTarget, error) {
	from, pin := r.lock.ReleaseVersion(), r.l.Pin.Version
	install := func(v string) string {
		return "install release " + v + " with the project's package manager and run again, or "
	}
	switch {
	case len(builds) > 0:
		b := builds[0]
		if r.given != "" && r.given != b.version {
			return upgradeTarget{}, refusedUpgrade(install(r.given)+"leave the version out",
				"the command gives release %s, and release %s is installed at %s", r.given, b.version, b.at)
		}
		if r.given == "" && pin != from && pin != b.version {
			return upgradeTarget{}, refusedUpgrade(install(pin)+"put "+r.l.PinPath+" back to release "+from,
				"%s names release %s, and release %s is installed at %s", r.l.PinPath, pin, b.version, b.at)
		}
		return upgradeTarget{version: b.version, how: "installed at " + b.at, installed: true}, nil
	case r.given != "":
		return upgradeTarget{version: r.given, how: "given on the command"}, nil
	case pin != from:
		return upgradeTarget{version: pin, how: "the release " + r.l.PinPath + " names"}, nil
	}
	newest := src.newest()
	if newest == "" || model.CompareVersions(newest, from) <= 0 {
		msg := fmt.Sprintf("%s holds release %s of %s, and its source lists none newer that is not withdrawn: nothing to upgrade", r.lockFile, from, r.l.Pin.Rulebook)
		if w, out := release.Listed(src.list, from); out {
			msg += "; release " + from + " is withdrawn, " + release.Shown(w.Reason)
		}
		return upgradeTarget{}, &upToDate{msg: msg}
	}
	return upgradeTarget{version: newest, how: "the newest the source lists, with no installed build found"}, nil
}

// open is nil when the source lists t and does not withdraw it, and it is no
// older than the lock's release: a stop otherwise, whichever way t was chosen.
func (r upgradeRead) open(t upgradeTarget, src upgradeSource) error {
	other := "name another release with --version"
	if t.installed {
		other = "install another release with the project's package manager"
	}
	if n := src.newest(); n != "" && model.CompareVersions(n, r.lock.ReleaseVersion()) > 0 {
		other += ", as " + n
	}
	if w, out := release.Listed(src.list, t.version); out {
		return refusedUpgrade(other, "release %s is withdrawn, %s, and is %s: %s", t.version, w.Date, t.how, release.Shown(w.Reason))
	}
	if !slices.Contains(src.versions, t.version) {
		return refusedUpgrade(other, "the source of %s lists no release %s, %s", r.l.Pin.Rulebook, t.version, t.how)
	}
	if model.CompareVersions(t.version, r.lock.ReleaseVersion()) < 0 {
		return olderTarget(r.l, t.version, t.how, r.lock.ReleaseVersion(), r.lockFile)
	}
	return nil
}

// atLock is how an upgrade whose target is the release the lock holds ends:
// nothing to upgrade, naming a newer release the source lists. Every installed
// build is held to the lock first, and a pin that names another release is
// refused, for the project would be left between the two.
func (r upgradeRead) atLock(t upgradeTarget, builds []installedBuild, newer string) error {
	if pin := r.l.Pin.Version; pin != t.version {
		return refusedUpgrade("leave the version out, or put "+r.l.PinPath+" back to release "+t.version,
			"%s holds release %s, %s, and %s names release %s", r.lockFile, t.version, t.how, r.l.PinPath, pin)
	}
	if err := r.heldBuilds(builds, t.version, r.lock.Files, theLock); err != nil {
		return err
	}
	msg := fmt.Sprintf("%s holds release %s of %s, %s: nothing to upgrade", r.lockFile, t.version, r.l.Pin.Rulebook, t.how)
	if newer != "" {
		msg += "; " + project.NewerLine(newer, t.version)
	}
	return &upToDate{msg: msg}
}

// heldBuilds refuses an installed build with a file that is not the one files
// names, by saying who holds the digests: it is not the release its manifest
// says it is.
func (r upgradeRead) heldBuilds(builds []installedBuild, version string, files []model.LockFile, by string) error {
	var wrong []string
	for _, b := range builds {
		for _, f := range heldInstalled(r.p.Tree, r.l.Root, b.at, files, by) {
			wrong = append(wrong, f.Msg)
		}
	}
	if len(wrong) == 0 {
		return nil
	}
	return refusedUpgrade("install release "+version+" again with the project's package manager, and change no installed file by hand", "%s", strings.Join(wrong, "; "))
}

// target is the release chosen, read and held: to the pin's content hash when
// the pin names it, and to what its source states of it when the project holds
// no record. Every installed build is held to its files.
func (r upgradeRead) target(ctx context.Context, t upgradeTarget, builds []installedBuild) (pinnedRelease, error) {
	pin := pinned{role: "project", rulebook: r.l.Pin.Rulebook, version: t.version, source: r.l.Pin.Source}
	hint := r.maintainer("for release " + t.version + " as its tag's message states it")
	if r.l.Pin.Version == t.version {
		pin.role, pin.hash, pin.field = "release", r.l.Pin.ContentHash, r.l.PinPath+": content_hash"
		hint = holdHint(pin)
	}
	got, err := r.fetched(ctx, pin, hint)
	if err != nil {
		return pinnedRelease{}, err
	}
	if id := bundleBook(got.doc).Identity; id.Name != pin.rulebook || id.Version != t.version {
		return pinnedRelease{}, refusedUpgrade(hint, "what the source gives as release %s of %s is the rulebook %s %s", t.version, pin.rulebook, id.Name, id.Version)
	}
	files := make([]model.LockFile, 0, len(got.held.List.Files))
	for _, f := range got.held.List.Files {
		files = append(files, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
	}
	return got, r.heldBuilds(builds, t.version, files, "release "+t.version)
}
