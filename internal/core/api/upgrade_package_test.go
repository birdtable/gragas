package coreapi_test

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// packageMove is a project at release 1.0.0 that has the package of 1.2.0
// installed. No copy of either is in the releases cache, and asked counts what
// their source is asked.
type packageMove struct {
	*porttest.World
	u     upProject
	asked *sourceAsked
}

func packageMoveOf(t *testing.T, change func(u *upProject)) *packageMove {
	t.Helper()
	u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0", git: true, run: "run-1"}
	if change != nil {
		change(&u)
	}
	w := upWorld(t, u)
	return &packageMove{World: w, u: u, asked: &sourceAsked{Medium: w.Ports().Medium, of: map[string]int{}}}
}

// says makes the tag of version hold message.
func (m *packageMove) says(version, message string) {
	m.SeedTag(upFrom, "v"+version, strings.Repeat("c", 40), message)
}

// fill places the filled copy of version, as another project's install left it.
func (m *packageMove) fill(t *testing.T, version string) model.Root {
	t.Helper()
	files := m.u.release(t, version)
	root, err := m.Ports().Medium.Fill(t.Context(), porttest.TreeSum(files), func(put func(string, []byte) error) error {
		for at, text := range files {
			if err := put(at, []byte(text)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// spoilFill places the filled copy of version with one file changed since.
func (m *packageMove) spoilFill(t *testing.T, version string) {
	t.Helper()
	files := maps.Clone(m.u.release(t, version))
	files["package.json"] += "\n"
	m.Seed(string(m.fill(t, version)), files)
}

// run is the upgrade's end, and what it says: its plan, or its refusal.
func (m *packageMove) run(t *testing.T) (model.Word, string) {
	t.Helper()
	p := m.Ports()
	p.Medium = m.asked
	ch, r, err := upgradeWith(t, p, m.World, m.u)
	if err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	if r != nil {
		return r.Word(), said(r)
	}
	out := ch.Apply(t.Context(), "")
	if out.Refusal != nil {
		return out.Word, said(out.Refusal)
	}
	return out.Word, sectionOf(out.Plan, project.UpgradeChanges)
}

// calls are the asks for a release and for a tag, as "release 1, tag 1".
func (m *packageMove) calls() string {
	return "release " + strconv.Itoa(m.asked.of["release"]) + ", tag " + strconv.Itoa(m.asked.of["tag"])
}

// lock is the lock the project has.
func (m *packageMove) lock(t *testing.T) model.LockRecord {
	t.Helper()
	text, ok := m.File(upRepo, upLock)
	if !ok {
		t.Fatal("the project has no lock")
	}
	lock, err := project.ReadLockRecord(upLock, []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

// TestUpgradeTakesThePackageItsTagStates: the target is read from the installed
// package once its own tag states a fingerprint the package has, with that one
// tag asked over the plan and the yes and no files of the target fetched. A
// typed hash over a silent tag, and a versions folder, read the target from the
// source, and the plan says why the package was not read. A fetched copy comes
// first and asks no tag. The next lock names the package's place each time, and
// the old one where nothing is installed.
//
// Risk: a package vouches for itself, or is left without a word; a project whose
// lock names no place never gets one. Planted: the vouch's hash passed over, the
// fetched copy looked for last, buildSaid empty, and the place not set.
func TestUpgradeTakesThePackageItsTagStates(t *testing.T) {
	t.Parallel()
	notReadFor := "it rests on your word; the installed package at " + installedAt + " was not read for it, since no tag of its source states its fingerprint; " +
		"it was compared whole with the release that was fetched, and the lock names its place"
	for name, c := range map[string]struct {
		change func(u *upProject)
		make   func(t *testing.T, m *packageMove)
		calls  string
		place  string
		says   string
	}{
		"its tag states it": {calls: "release 1, tag 1", place: installedAt, says: "which its tag states; it was read as the installed package at " + installedAt},
		"typed, over a silent tag": {calls: "release 2, tag 1", place: installedAt, says: notReadFor,
			change: func(u *upProject) { u.hash = porttest.TreeSum(upRelease(t, "1.2.0")) },
			make:   func(_ *testing.T, m *packageMove) { m.says("1.2.0", "a tag\n") }},
		"a versions folder": {calls: "release 2, tag 1", place: installedAt, says: notReadFor,
			change: func(u *upProject) { u.git = false }},
		"beside a fetched copy": {calls: "release 1, tag 0", place: installedAt, says: "which its tag states", make: func(t *testing.T, m *packageMove) {
			t.Helper()
			if _, err := releasedRoot(t.Context(), m.Ports().Medium, upFrom, "v1.2.0"); err != nil {
				t.Fatal(err)
			}
		}},
		"none installed": {calls: "release 2, tag 0", place: "vendor/rulebook", says: "which its tag states", change: func(u *upProject) {
			r := upRelease(t, "1.0.0")
			u.installed = ""
			u.files = map[string]string{upLock: strings.Replace(upLockOf("1.0.0", porttest.TreeSum(r), r), `"package":""`, `"package":"vendor/rulebook"`, 1)}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := packageMoveOf(t, c.change)
			if c.make != nil {
				c.make(t, m)
			}
			word, told := m.run(t)
			if word != model.Done || !strings.Contains(told, c.says) {
				t.Fatalf("the upgrade ended %s:\n%s\nwant done, saying %q", word, told, c.says)
			}
			if got := m.calls(); got != c.calls {
				t.Errorf("the source was asked %q; want %q", got, c.calls)
			}
			sum := porttest.TreeSum(m.u.release(t, "1.2.0"))
			if lock := m.lock(t); lock.First().Package != c.place || lock.First().Fingerprint != sum || lock.First().Version != "1.2.0" || m.u.git && lock.First().Commit == "" {
				t.Errorf("the lock names %q at %s, release %s, commit %q; want %q at %s and a git source's commit", lock.First().Package, lock.First().Fingerprint, lock.First().Version, lock.First().Commit, c.place, sum)
			}
		})
	}
}

// TestUpgradeReadsTheOldReleaseByItsOwnTag: with no fetched copy of the lock's
// release, the copy an install filled is read once that release's own tag states
// the lock's fingerprint, and the answer does not serve the target, whose tag is
// asked too. A silent tag and a source out of reach are not ready, a tag that
// states another hash and a copy changed since are refused, and none of them
// leads on to the source.
//
// Risk: the lock's fingerprint alone vouches for a filled copy, or one tag's
// answer serves both releases. Planted: the ask of the old tag left out, and
// each end of it led on to the source.
func TestUpgradeReadsTheOldReleaseByItsOwnTag(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		make  func(t *testing.T, m *packageMove)
		word  model.Word
		calls string
		says  string
	}{
		"its tag states it": {word: model.Done, calls: "release 0, tag 2", says: "the lock moves from release 1.0.0 to 1.2.0"},
		"a silent tag": {word: model.NotReady, calls: "release 0, tag 1", says: "gragas fetch --apply",
			make: func(_ *testing.T, m *packageMove) { m.says("1.0.0", "a tag\n") }},
		"its tag states another": {word: model.Refused, calls: "release 0, tag 1", says: upLock,
			make: func(_ *testing.T, m *packageMove) {
				m.says("1.0.0", porttest.TagMessage("fixture-parent", "1.0.0", "t2:"+strings.Repeat("d", 64)))
			}},
		"the source is away": {word: model.NotReady, calls: "release 0, tag 0", says: "could not be read",
			make: func(_ *testing.T, m *packageMove) { m.asked.Medium = noTags{m.asked.Medium} }},
		"the copy was changed": {word: model.Refused, calls: "release 0, tag 1", says: "gragas fetch --apply",
			make: func(t *testing.T, m *packageMove) { t.Helper(); m.spoilFill(t, "1.0.0") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := packageMoveOf(t, nil)
			m.fill(t, "1.0.0")
			if c.make != nil {
				c.make(t, m)
			}
			before := heldFiles(t, m.World, upRepo)
			word, told := m.run(t)
			if word != c.word || !strings.Contains(told, c.says) {
				t.Errorf("the upgrade ended %s:\n%s\nwant %s, saying %q", word, told, c.word, c.says)
			}
			if got := m.calls(); got != c.calls && name != "the source is away" {
				t.Errorf("the source was asked %q; want %q", got, c.calls)
			}
			if m.asked.of["release"] != 0 {
				t.Error("the source was asked for a release's files")
			}
			if c.word != model.Done {
				asBefore(t, before, heldFiles(t, m.World, upRepo))
			}
		})
	}
}

// TestARefusedPackageNeverLeadsAnUpgradeToTheSource: once the target's tag is
// asked, a refusal ends the upgrade. The source holds the right release each
// time; it is asked for no file of it, and nothing is written.
//
// Risk: a changed package is passed over in silence. Planted: the refusal of the
// package, and of its filled copy, led on to the source.
func TestARefusedPackageNeverLeadsAnUpgradeToTheSource(t *testing.T) {
	t.Parallel()
	other := "t2:" + strings.Repeat("d", 64)
	for name, c := range map[string]struct {
		change func(u *upProject)
		make   func(t *testing.T, m *packageMove)
		word   model.Word
		says   string
	}{
		"a changed package": {word: model.Refused, says: installedAt, change: func(u *upProject) {
			u.files = map[string]string{installedAt + "/package.json": upRelease(t, "1.2.0")["package.json"] + "\n"}
		}},
		"a changed filled copy": {word: model.Refused, says: "take the folder filled out of the releases cache",
			make: func(t *testing.T, m *packageMove) { t.Helper(); m.spoilFill(t, "1.2.0") }},
		"a silent tag": {word: model.Refused, says: "made with gragas release",
			make: func(_ *testing.T, m *packageMove) { m.says("1.2.0", "a tag\n") }},
		"a tag of another rulebook": {word: model.Refused, says: "another-book", make: func(t *testing.T, m *packageMove) {
			t.Helper()
			m.says("1.2.0", porttest.TagMessage("another-book", "1.2.0", porttest.TreeSum(m.u.release(t, "1.2.0"))))
		}},
		"another hash typed": {word: model.Refused, says: "--content-hash", change: func(u *upProject) { u.hash = other }},
		"the source is away": {word: model.NotReady, says: "could not be read",
			make: func(_ *testing.T, m *packageMove) { m.asked.Medium = noTags{m.asked.Medium} }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := packageMoveOf(t, c.change)
			if c.make != nil {
				c.make(t, m)
			}
			before := heldFiles(t, m.World, upRepo)
			word, told := m.run(t)
			if word != c.word || !strings.Contains(told, c.says) || strings.Contains(told, "--installed") {
				t.Errorf("the upgrade ended %s: %s; want %s, saying %q and nothing of --installed", word, told, c.word, c.says)
			}
			if got := m.asked.of["release"]; got != 1 {
				t.Errorf("the source was asked for %d releases; want the lock's alone", got)
			}
			if _, err := m.Ports().Medium.Held(t.Context(), upFrom, "1.2.0"); !errors.Is(err, port.ErrNotFetched) {
				t.Errorf("the releases cache answers %v for the target; want no fetched copy", err)
			}
			asBefore(t, before, heldFiles(t, m.World, upRepo))
		})
	}
}

// TestUpgradeHoldsThePackageWhole: a package with one file more than the target,
// or with a link for one of its files, is refused whichever way the target is read, and the project stays as it was.
// check refuses the place of such a package, so no lock may name it.
//
// Risk: the lock names a package that was never held whole. Planted: heldWhole
// left out of target.
func TestUpgradeHoldsThePackageWhole(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(u *upProject)
		make   func(t *testing.T, m *packageMove)
	}{
		"filled from it now": {},
		"beside a fetched copy": {make: func(t *testing.T, m *packageMove) {
			t.Helper()
			if _, err := releasedRoot(t.Context(), m.Ports().Medium, upFrom, "v1.2.0"); err != nil {
				t.Fatal(err)
			}
		}},
		"beside a filled copy": {make: func(t *testing.T, m *packageMove) { t.Helper(); m.fill(t, "1.2.0") }},
		"typed, over a silent tag": {change: func(u *upProject) { u.hash = porttest.TreeSum(upRelease(t, "1.2.0")) },
			make: func(_ *testing.T, m *packageMove) { m.says("1.2.0", "a tag\n") }},
		"a versions folder": {change: func(u *upProject) { u.git = false }},
		"a link beside a fetched copy": {change: func(u *upProject) {
			u.files = map[string]string{"kept/rulebook.json": upRelease(t, "1.2.0")["rulebook.json"]}
		}, make: func(t *testing.T, m *packageMove) {
			t.Helper()
			if _, err := releasedRoot(t.Context(), m.Ports().Medium, upFrom, "v1.2.0"); err != nil {
				t.Fatal(err)
			}
			m.Link(upRepo, installedAt+"/rulebook.json", "../../../kept/rulebook.json")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := packageMoveOf(t, func(u *upProject) {
				u.files = map[string]string{installedAt + "/presets/added.json": "{}\n"}
				if c.change != nil {
					c.change(u)
				}
			})
			if c.make != nil {
				c.make(t, m)
			}
			before := heldFiles(t, m.World, upRepo)
			word, told := m.run(t)
			if want := "the installed package at " + installedAt + " is not taken"; word != model.Refused || !strings.Contains(told, want) || strings.Contains(told, "--installed") {
				t.Errorf("the upgrade ended %s: %s; want refused, saying %q and nothing of --installed", word, told, want)
			}
			asBefore(t, before, heldFiles(t, m.World, upRepo))
		})
	}
}

// TestAWithdrawnPackageStopsAnUpgrade: an installed package of a release its
// source withdraws is refused before any tag of it is asked, as a fetched one is.
//
// Risk: a package goes round the list, since its source is not fetched from.
func TestAWithdrawnPackageStopsAnUpgrade(t *testing.T) {
	t.Parallel()
	m := packageMoveOf(t, func(u *upProject) {
		u.withdrawn = "format: 1\nwithdrawn:\n  - release: 1.2.0\n    reason: a rule that refuses good code\n    date: 2026-11-20\n"
	})
	before := heldFiles(t, m.World, upRepo)
	word, told := m.run(t)
	if word != model.Refused || !strings.Contains(told, "1.2.0") || !strings.Contains(told, "withdr") {
		t.Errorf("the upgrade ended %s: %s; want refused, naming the withdrawn release", word, told)
	}
	if got := m.calls(); got != "release 1, tag 0" {
		t.Errorf("the source was asked %q; want the lock's release alone", got)
	}
	asBefore(t, before, heldFiles(t, m.World, upRepo))
}

// TestAnUnapprovedPluginOfAPackageStopsAnUpgrade: a target read from an
// installed package brings no yes of its own: its plugin, which this machine has
// not approved, ends the upgrade in the words it ends on for a fetched release,
// and the project's own plugin is opened no more often than for that one.
//
// Risk: an install that puts a plugin on disk stands in for the approval.
func TestAnUnapprovedPluginOfAPackageStopsAnUpgrade(t *testing.T) {
	t.Parallel()
	ends, opens := map[bool]string{}, map[bool]int{}
	for _, installed := range []bool{false, true} {
		var pl *porttest.StandinPlugin
		m := packageMoveOf(t, func(u *upProject) {
			u.places, u.spoil = map[string]string{"1.2.0": placedText}, mergesOwn()
			u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				t.Helper()
				pl = joins(w, rootOf(t, w))
			}
			if !installed {
				u.installed = ""
			}
		})
		before := heldFiles(t, m.World, upRepo)
		word, told := m.run(t)
		ends[installed] = string(word) + ": " + told
		if word != model.NotReady || !strings.Contains(told, "gragas plugin approve") {
			t.Errorf("the upgrade with a package installed (%t) ended %s; want not ready, naming the approval", installed, ends[installed])
		}
		opens[installed], _ = pl.Opened()
		asBefore(t, before, heldFiles(t, m.World, upRepo))
	}
	if opens[true] != opens[false] {
		t.Errorf("the plugin was opened %d times for a package and %d for a fetched release", opens[true], opens[false])
	}
	if ends[true] != ends[false] {
		t.Errorf("a release from a package ends\n%s\nand a fetched one\n%s", ends[true], ends[false])
	}
}
