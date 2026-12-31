package coreapi

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// engineReady holds the build engine to asks, the engine minimum of a release
// (S40): a build below it is *olderEngine, naming both versions. A release that
// names no minimum, "", asks for none. A build whose version names no release
// (an untagged or unstamped build, model.EngineRelease's 0.0.0) is not held to
// it, since nothing can be said of it: the row it answers, whole, says so, and
// the run goes on, as it does for a minimum that is no version, whose words say
// shows, with no login in them.
func engineReady(asks, engine string, say func(string) string) (string, error) {
	if asks == "" {
		return "", nil
	}
	if !model.VersionWhole(asks) {
		shown, _ := hideLogins(asks)
		return fmt.Sprintf("%s: the release asks for %q, which is not a version", project.NotCheckedEngine, say(shown)), nil
	}
	release := model.EngineRelease(engine)
	if release == "0.0.0" {
		return fmt.Sprintf("%s: this build is %q, which names no release", project.NotCheckedEngine, engine), nil
	}
	if model.CompareVersions(release, asks) < 0 {
		return "", &olderEngine{is: release, asks: asks}
	}
	return "", nil
}

// engineMinimum is the engine minimum b's tested set names, "" for none.
func engineMinimum(b model.Book) string {
	if t := b.Identity.Tested; t != nil {
		return t.MinEngine
	}
	return ""
}

// olderEngine is a build below the engine minimum a release asks for. Both are
// versions, as engineReady judged them.
type olderEngine struct{ is, asks string }

func (e *olderEngine) what() string {
	return "this gragas is " + e.is + ", below the " + e.asks + " the release asks for"
}

func (e *olderEngine) Error() string {
	return ErrNotReady.Error() + ": " + e.what() + "; install gragas " + e.asks + " or later"
}

func (e *olderEngine) Unwrap() error { return ErrNotReady }

// NewerEngine is what a read says that ended on a release which asks for a
// newer gragas than this build, and the version it asks for; false for any other
// error.
func NewerEngine(err error) (what, asks string, ok bool) {
	older, ok := errors.AsType[*olderEngine](err)
	if !ok {
		return "", "", false
	}
	return older.what(), older.asks, true
}

// movedTagSections are movedTagSection of each release of got, the releases of
// the forms f names.
func movedTagSections(f ProjectInit, got pinnedRelease) []model.Section {
	releases := releasesOf(got)
	var lines []string
	for i, v := range f.each() {
		if m := releases[i].held.Moved; m != nil {
			lines = append(lines, movedTagSaid(v.Version, m))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return []model.Section{{Title: "warning", Lines: lines}}
}

// releaseChecks adds to out what the release read says of the project (S14,
// section 16): the lock's where the pin was bumped past it (project.AtLock),
// else the pin's. It finds an archived rulebook, a lock that holds another
// release than the pin's file names (an upgrade owed, l.Bumped where AtLock
// moved the pin), and each tool this run found at a version the release's
// tested set does not hold. found is the run's own rows (FoundTools.states),
// never the state file's, which another run wrote.
// A pinned release's rulebook may have been archived since: the withdrawn
// list the state step took (taken) says so when it names an archive, a
// warning as of that list. Only that the list names one decides: its
// successor and date are the unsigned list's word, shown and never followed.
// Where no list was taken, no later release is read here, so a row says that
// was not checked. A tool found when the release holds no tested set is a
// row, not a finding: the set is not known. It reads nothing.
func releaseChecks(l project.Loaded, books []model.Book, lockName string, found []model.StateTool, taken []listRead, out model.ProjectCheck) model.ProjectCheck {
	for i := range l.Pin.Entries() {
		out = entryReleaseChecks(l, i, books[i], lockName, taken[i], out)
	}
	if len(found) == 0 {
		return out
	}
	// the tested set of a join is the first rulebook's
	tested := books[0].Identity.Tested
	if !tested.NamesTools() {
		names := make([]string, len(found))
		for i, t := range found {
			names[i] = t.Name + " " + t.Version
		}
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "tool versions: not checked against the tested set, in which the release names no tool: found " + strings.Join(names, ", ")})
		return out
	}
	for _, t := range found {
		if t.Tested {
			continue
		}
		out.Findings = append(out.Findings, gateFinding(model.GateUntestedVersion, "tool "+t.Name, l.PinPath, 0,
			"warning: "+t.Name+" "+t.Version+" is not in the tested set of the pinned release, which holds "+testedOf(tested, t.Name),
			"run "+t.Name+" at a version the tested set holds, or pin a release tested on "+t.Version))
	}
	return out
}

// entryReleaseChecks is what releaseChecks says of the pin's entry i alone,
// whose release's book is b and whose withdrawn list the run took as taken.
func entryReleaseChecks(of project.Loaded, i int, b model.Book, lockName string, taken listRead, out model.ProjectCheck) model.ProjectCheck {
	l := of.Of(i)
	pin := l.Pin
	written := pin.Version
	if l.Bumped != "" {
		written = l.Bumped
	}
	switch {
	case b.Identity.Kind == model.KindArchived:
		out.Findings = append(out.Findings, gateFinding(model.GateArchived, "rulebook "+pin.Rulebook, l.PinPath, 0,
			archivedRelease(pin.Rulebook),
			"pin a rulebook that is kept; the switch plan carries the project over"))
	case pin.Version != "" && taken.taken && taken.archived != nil:
		out.Findings = append(out.Findings, gateFinding(model.GateArchived, "rulebook "+pin.Rulebook, l.PinPath, 0,
			archivedByList(pin.Rulebook, taken.asOf, *taken.archived),
			"pin a rulebook that is kept; the switch plan carries the project over"))
	case pin.Version != "" && !taken.taken:
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: ofRulebook(of, i) + project.NotCheckedArchived + ": no later release of the rulebook is read here"})
	}
	if held := l.Records.Lock.ReleaseVersion(); held != "" && written != "" && held != written {
		how := "differs from"
		if model.VersionOrdered(held) && model.VersionOrdered(written) && model.CompareVersions(held, written) < 0 {
			how = "is behind"
		}
		file := l.PinPath
		if lockName != "" {
			file = path.Join(l.Folder, lockName)
		}
		out.Findings = append(out.Findings, gateFinding(model.GateUpgradeOwed, releaseEntity(of, i, written), file, 0,
			"warning: "+ofRulebook(of, i)+"the lock holds release "+held+", which "+how+" the pin's "+written+": an upgrade is owed, and until its yes check, explain and status read release "+held,
			"accept the upgrade plan to release "+written+", or set the pin back to "+held))
	}
	return out
}

// droppedRulebooks adds a finding for each rulebook the lock holds and the pin
// no longer names: no rule of it was checked. An entry taken out of the lock as
// well is not seen.
func droppedRulebooks(l project.Loaded, lockName string, mask func(string) string, out model.ProjectCheck) model.ProjectCheck {
	if l.Records.Lock == nil {
		return out
	}
	entries := l.Pin.Entries()
	file := l.PinPath
	if lockName != "" {
		file = path.Join(l.Folder, lockName)
	}
	for _, held := range l.Records.Lock.Rulebooks {
		if slices.ContainsFunc(entries, func(e model.PinEntry) bool { return e.Rulebook == held.Release }) {
			continue
		}
		name, version := mask(model.Shown(held.Release)), model.Shown(held.Version)
		out.Findings = append(out.Findings, gateFinding(model.GateUpgradeOwed, "release "+version+" of "+name, file, 0,
			"the rulebook "+name+": the lock holds release "+version+", and the pin no longer names the rulebook, so none of its rules was checked",
			"put its entry back in "+l.PinPath))
	}
	return out
}

// releaseEntity is what a finding of the release version of the pin's entry i
// is keyed by.
func releaseEntity(l project.Loaded, i int, version string) string {
	if len(l.Pin.More) == 0 {
		return "release " + version
	}
	return "release " + version + " of " + l.Pin.Entries()[i].Rulebook
}

// testedOf is the versions of tool the tested set holds, in its order, or
// "no version of it" when it holds none.
func testedOf(t *model.Tested, tool string) string {
	var out []string
	for _, v := range t.Tools {
		if v.Name == tool {
			out = append(out, v.Version)
		}
	}
	if len(out) == 0 {
		return "no version of it"
	}
	return strings.Join(out, ", ")
}

// heldAtPin holds the cached copy of l's pinned release to the lock where the
// lock holds that release, as AtLock holds the lock's copy where the pin was
// bumped past it: the lock's fingerprint says the copy is the tree the lock's
// yes accepted, and the digest the lock holds for each file of the release
// says each file of it is that release's. A folder pin, a project with
// no lock and a pin AtLock moved hold nothing more here. Only check holds it:
// explain's warm read reads the lock and the manifests, not the book.
func heldAtPin(tree port.Tree, l project.Loaded) error {
	if l.Bumped != "" || l.Pin.Version == "" || l.Records.Lock.ReleaseVersion() != l.Pin.Version {
		return nil
	}
	if err := heldToLock(tree, l.Records.Lock)(l.Rulebook, l.Sum); err != nil {
		return &project.PinError{Path: l.PinPath, Msg: fmt.Sprintf("the cached release %s of %s is not held to the lock, and is not read: %v", l.Pin.Version, l.Pin.Rulebook, err)}
	}
	return nil
}

// movedTagWarnings are a warning for each release the lock holds whose tag
// names another commit than the lock keeps, none where none does, when the
// lock holds no commit, or when no release was read from a bundle (got nil: a
// folder pin, or a release with none). got is the copy the check read and
// verified, with the lock's commit in the want (heldAtLock). The fingerprint
// still holds the release, so this warns and ends nothing.
func movedTagWarnings(l project.Loaded, got *pinnedRelease) []string {
	if got == nil {
		return nil
	}
	var out []string
	for i, e := range releasesOf(*got) {
		if e.moved != nil {
			v := l.Of(i)
			out = append(out, "warning: "+ofRulebook(l, i)+movedTagSaid(v.Pin.Version, e.moved))
		}
	}
	return out
}

// ofRulebook begins what is said of the pin's entry i: its name, where the pin
// lists several.
func ofRulebook(l project.Loaded, i int) string {
	if len(l.Pin.More) == 0 {
		return ""
	}
	return "the rulebook " + l.Pin.Entries()[i].Rulebook + ": "
}

// heldCommit is the commit lock names the release of the rulebook name at, and
// now where it holds no release of it, another one or the release to another
// fingerprint, or names no commit. init
// and upgrade leave it in the lock: a tag that moved is said, not written over it.
func heldCommit(lock model.LockRecord, name, version, fingerprint, now string) string {
	at := slices.IndexFunc(lock.Rulebooks, func(r model.LockRulebook) bool { return r.Release == name })
	if at < 0 {
		return now
	}
	held := lock.Rulebooks[at]
	if held.Commit == "" || held.Version != version || held.Fingerprint != fingerprint {
		return now
	}
	return held.Commit
}

// movedTagSection is the warning of a plan that leaves the lock's commit where
// the tag of version moved, none where it did not.
func movedTagSection(version string, m *release.Moved) []model.Section {
	if m == nil {
		return nil
	}
	return []model.Section{{Title: "warning", Lines: []string{movedTagSaid(version, m)}}}
}

// movedTagSaid is what check, init and upgrade say of the tag of release
// version that names another commit than the lock.
func movedTagSaid(version string, m *release.Moved) string {
	return fmt.Sprintf("the tag for %s moved: the lock holds it at %s and it names %s now; the content hash still holds, so the release is the same one", version, m.Locked, m.Now)
}
