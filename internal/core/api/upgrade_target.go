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
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// upgradeTarget is the release chosen, and how, in the plan's words.
type upgradeTarget struct {
	version string
	how     howChosen
	// installed says the target is the version of an installed build.
	installed bool
}

// upgradable is nil when the project l, with lock in file, can be upgraded as
// far as its own files say: upToDate when the pin names a folder, and a stop
// when there is no lock (errNoLock), the lock names another rulebook or no release's
// version, the version given is none, or, with none given, the pin was put
// back behind the lock.
func upgradable(l project.Loaded, lock *model.LockRecord, file, given string, said sayer) error {
	switch {
	case l.Pin.Version == "":
		return &upToDate{said: func(say func(string) string) string {
			return saidBy("/", l.PinPath, say) + " names the rulebook's folder " + saidBy("/", l.Pin.Source, say) + ", read as it stands: there is no release to upgrade"
		}}
	case lock == nil:
		return &upgradeStop{word: model.NotReady, wayOn: advise("put " + file + " back as it was committed; " + project.InitLine + " is for a project that was never locked"), cause: errNoLock,
			msg: fmt.Sprintf("no %s beside %s: the project holds no release to upgrade from", file, l.PinPath)}

	case lock.First().Release != "" && lock.First().Release != l.Pin.Rulebook:
		return refusedUpgrade(toType(statusLine), "%s holds the rulebook %s, and %s names %s: moving to another rulebook is a switch, not an upgrade", file, lock.First().Release, l.PinPath, l.Pin.Rulebook)
	case !versionText(lock.ReleaseVersion()):
		return refusedUpgrade(toType(statusLine), "%s holds release %s of %s, which is not the version of a release a source lists", file, lock.ReleaseVersion(), l.Pin.Rulebook)
	case given != "" && !versionText(given):
		return refusedUpgrade(advise("name the release to upgrade to by its version, as 1.2.0"), "the command gives the release %q, which is not a version", said.say(given))
	case given == "" && model.CompareVersions(l.Pin.Version, lock.ReleaseVersion()) < 0:
		return olderTarget(l, l.Pin.Version, howChosen{"the release ", l.PinPath, " names"}, lock.ReleaseVersion(), file)
	}
	return nil
}

// rulebookNames are the rulebooks of entries, as a refusal of several names
// them.
func rulebookNames(entries []model.PinEntry) string {
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Rulebook)
	}
	return strings.Join(names, ", ")
}

// unlocked is the stop of a project with no lock: that its pin names the
// rulebook's source, which init replaces, when the release was not made with gragas release;
// that it holds no rulebook.json, which init sets up on a newer one;
// that the release is refused, when it is not the one pinned; and otherwise
// noLock, which holds whatever the release is.
func unlocked(ctx context.Context, p port.Ports, rs Releases, l project.Loaded, noLock error) error {
	why, err := holdsSource(ctx, p, rs, l.Pin, "", readPinned)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case why == release.NoTable:
		return notReadyUpgrade(toType(project.InitLine), "release %s of %s, which %s names, %s: %s sets the project up on a newer one",
			l.Pin.Version, l.Pin.Rulebook, l.PinPath, why, project.InitLine)
	case why != "":
		return notReadyUpgrade(toType(project.InitLine), "release %s of %s, which %s names, %s: %s, and %s then sets the project up on it",
			l.Pin.Version, l.Pin.Rulebook, l.PinPath, why, release.MadeFirst, project.InitLine)
	case RefusedRelease(err):
		return refusedOver(err, advise("ask the maintainer of "+l.Pin.Rulebook+" for release "+l.Pin.Version+" as its tag's message states it"), "%v", err)
	}
	return noLock
}

// olderTarget is the stop of a target older than the release the lock in file
// holds.
func olderTarget(l project.Loaded, to string, how howChosen, from, file string) error {
	return refusedUpgrade(toType(statusLine), "release %s of %s, %s, is older than %s, which %s holds: an upgrade moves a project forward", to, l.Pin.Rulebook, how, from, file)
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
			return upgradeTarget{}, refusedUpgrade(advise(install(r.given)+"leave the version out"),
				"the command gives release %s, and release %s is installed at %s", r.given, b.version, b.at)
		}
		if r.given == "" && pin != from && pin != b.version {
			return upgradeTarget{}, refusedUpgrade(advise(install(pin)+"put "+r.l.PinPath+" back to release "+from),
				"%s names release %s, and release %s is installed at %s", r.l.PinPath, pin, b.version, b.at)
		}
		return upgradeTarget{version: b.version, how: howChosen{before: "installed at ", at: b.at}, installed: true}, nil
	case r.given != "":
		return upgradeTarget{version: r.given, how: howChosen{before: "given on the command"}}, nil
	case pin != from:
		return upgradeTarget{version: pin, how: howChosen{"the release ", r.l.PinPath, " names"}}, nil
	}
	newest := src.newest()
	if newest == "" || model.CompareVersions(newest, from) <= 0 {
		if err := r.givenHeld(from, r.lock.First().Fingerprint, r.lockFile); err != nil {
			return upgradeTarget{}, err
		}
		// a newer gragas moves the lock's row with no newer release
		row, _, err := gragasRow(r.stamp, r.checksums, r.lock.Gragas)
		if err != nil {
			return upgradeTarget{}, err
		}
		if row != r.lock.Gragas || r.recordOwed {
			return upgradeTarget{version: from, how: howChosen{before: "the one the lock holds"}}, nil
		}
		w, out := release.Listed(src.list, from)
		return upgradeTarget{}, &upToDate{said: func(say func(string) string) string {
			msg := r.lockHolds(from, say) + ", and its source lists none newer that is not withdrawn: nothing to upgrade"
			if out {
				msg += "; release " + say(from) + " is withdrawn, " + release.Shown(say(r.said.say(w.Reason)))
			}
			return msg
		}}
	}
	return upgradeTarget{version: newest, how: howChosen{before: "the newest the source lists, with no installed build found"}}, nil
}

// withdrawnTarget is why a release the list withdraws is no target, for
// upgrade and for init: how says where the release was chosen.
func withdrawnTarget(version, date, how, reason string) string {
	return fmt.Sprintf("release %s is withdrawn, %s, and is %s: %s", version, date, how, release.Shown(reason))
}

// open is nil when the source lists t and does not withdraw it, and it is no
// older than the lock's release: a stop otherwise, whichever way t was chosen.
func (r upgradeRead) open(t upgradeTarget, src upgradeSource) error {
	other := "name another release with --to"
	if t.installed {
		other = "install another release with the project's package manager"
	}
	if n := src.newest(); n != "" && model.CompareVersions(n, r.lock.ReleaseVersion()) > 0 {
		other += ", as " + n
	}
	if w, out := release.Listed(src.list, t.version); out {
		return refusedUpgrade(advise(other), "%s", withdrawnTarget(t.version, w.Date, t.how.String(), r.said.say(w.Reason)))
	}
	if !slices.Contains(src.versions, t.version) {
		return refusedUpgrade(advise(other), "the source of %s lists no release %s, %s", r.l.Pin.Rulebook, t.version, t.how)
	}
	if model.CompareVersions(t.version, r.lock.ReleaseVersion()) < 0 {
		return olderTarget(r.l, t.version, t.how, r.lock.ReleaseVersion(), r.lockFile)
	}
	return nil
}

// atLock is how an upgrade whose target is the release the lock holds ends:
// nothing to upgrade, naming a newer release the source lists. Every installed
// build is held to the lock first, and a pin that names another release is
// refused, for the project would be left between the two. It is nil where the
// lock's gragas row moves, which is an upgrade of its own.
func (r upgradeRead) atLock(t upgradeTarget, builds []installedBuild, newer string) error {
	if pin := r.l.Pin.Version; pin != t.version {
		return refusedUpgrade(advise("leave the version out, or put "+r.l.PinPath+" back to release "+t.version),
			"%s holds release %s, %s, and %s names release %s", r.lockFile, t.version, t.how, r.l.PinPath, pin)
	}
	if err := r.heldBuilds(builds, t.version, r.lock.First().Files, theLock); err != nil {
		return err
	}
	if err := r.givenHeld(t.version, r.lock.First().Fingerprint, r.lockFile); err != nil {
		return err
	}
	if err := r.yesAtLock(t.version); err != nil {
		return causedAtLock(err)
	}
	if row, _, err := gragasRow(r.stamp, r.checksums, r.lock.Gragas); err != nil || row != r.lock.Gragas || r.recordOwed {
		return err
	}
	return &upToDate{said: func(say func(string) string) string {
		msg := r.lockHolds(t.version, say) + ", " + t.how.said(say) + ": nothing to upgrade"
		if newer != "" {
			msg += "; " + project.NewerLine(say(newer), say(t.version))
		}
		return msg
	}}
}

// lockHolds names the lock's file and the release version of the rulebook in it.
func (r upgradeRead) lockHolds(version string, say func(string) string) string {
	return saidBy("/", r.lockFile, say) + " holds release " + say(version) + " of " + say(r.l.Pin.Rulebook)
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
	return refusedUpgrade(advise("install release "+version+" again with the project's package manager, and change no installed file by hand"), "%s", strings.Join(wrong, "; "))
}

// givenHeld refuses a content hash given on the command that is not the one
// file holds release version to already: the command replaces no record.
func (r upgradeRead) givenHeld(version, hash, file string) error {
	if r.givenHash == "" || r.givenHash == hash {
		return nil
	}
	return refusedUpgrade(advise("ask the maintainer of "+r.l.Pin.Rulebook+" which fingerprint release "+version+" has, and put "+file+" back as it was committed if it was changed"),
		"the command gives the content hash %s, and %s holds release %s to %s: one release has one fingerprint", release.Shown(r.said.say(r.givenHash)), file, version, hash)
}

// target is the release chosen, read and held: to the hash given on the
// command, when one is, and to what its source states of it, whether the pin
// names it or not. Every installed build is held to its files, and the one whose
// place the next lock names is held whole.
func (r upgradeRead) target(ctx context.Context, t upgradeTarget, builds []installedBuild) (pinnedRelease, error) {
	pin := pinned{role: "project", rulebook: r.l.Pin.Rulebook, version: t.version, source: r.l.Pin.Source, engine: &r.ask.Engine}
	hint := r.maintainer("for release " + t.version + " as its tag's message states it")
	if r.givenHash != "" {
		pin.hash, pin.field = r.givenHash, contentHashFlag
		hint = holdHint(pin)
	}
	if t.version == r.lock.ReleaseVersion() {
		// the gragas row moves alone: read as locked reads, so a tag moved to another tree is refused
		pin.hash, pin.field, pin.commit = r.lock.First().Fingerprint, r.lockFile+": fingerprint", r.lock.First().Commit
		hint = "put " + r.lockFile + " back as it was committed, or " + r.maintainer("whether release "+t.version+" was changed")
	}
	got, err := r.fetched(ctx, pin, hint, r.packages.target(r.l.Root, buildPlace(builds, "")))
	if err != nil {
		return pinnedRelease{}, err
	}
	if id := got.book.Identity; id.Name != pin.rulebook || id.Version != t.version {
		return pinnedRelease{}, refusedUpgrade(advise(hint), "what the source gives as release %s of %s is the rulebook %s %s", t.version, pin.rulebook, id.Name, id.Version)
	}
	files := make([]model.LockFile, 0, len(got.held.List.Files))
	for _, f := range got.held.List.Files {
		files = append(files, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
	}
	if err := r.heldBuilds(builds, t.version, files, "release "+t.version); err != nil {
		return pinnedRelease{}, err
	}
	return got, r.heldWhole(ctx, builds, t.version, got.held)
}

// heldWhole refuses the installed build whose place the next lock names where
// it is not the release got, whichever way that was read: heldBuilds sees only
// the files the release lists, and a package may hold one more.
func (r upgradeRead) heldWhole(ctx context.Context, builds []installedBuild, version string, got release.Fetched) error {
	at := buildPlace(builds, "")
	if at == "" {
		return nil
	}
	err := installedPackage{tree: r.p.Tree, root: r.l.Root, at: at}.differs(ctx, digestsOf(got))
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return refusedUpgrade(installAgain(version), "%s", wrongPackage(at, r.l.Pin.Rulebook+" "+version, err))
}

// changelog is the changelog of the release to, nil when it ships none, which
// its plan says. One in a newer contract than this build reads is not ready, and
// one that is no changelog is refused: a plan made without it would leave out
// what the move asks of the project.
func (r upgradeRead) changelog(to pinnedRelease) (*model.Changelog, error) {
	if listedDigest(to.held, FolderChangelog) == "" {
		return nil, nil
	}
	data, err := listedFile(r.p.Tree, to.held, FolderChangelog, "what it asks of a project is not known")
	if err != nil {
		return nil, refusedOver(err, toType("gragas upgrade"), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	log, err := contract.ReadChangelog(data, contract.Schemas{Check: r.ask.Releases.Contracts, Files: r.p.Assets})
	if _, newer := errors.AsType[*contract.NotReady](err); newer {
		return nil, notReadyUpgrade(advise("install a gragas that reads this release "+againLine), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	if err != nil {
		return nil, refusedUpgrade(advise(r.maintainer("to mend release "+to.pin.version)), "the %s of release %s of %s: %v", FolderChangelog, to.pin.version, to.pin.rulebook, err)
	}
	return &log, nil
}
