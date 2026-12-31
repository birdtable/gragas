package coreapi_test

import (
	"cmp"
	"errors"
	"github.com/birdtable/gragas/internal/core/format"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	upRepo     = "/proj"
	upFrom     = "/versions"
	upLock     = ".gragas/lock.json"
	upState    = ".gragas/state.json"
	upWaivers  = ".gragas/waivers.jsonl"
	upManifest = ".gragas/manifest.json"
	noneOut    = "format: 1\nwithdrawn: []\n"
)

// upProject is a project of the stand-in rulebook for an upgrade to plan: the
// versions its source lists, the ones the pin and the lock hold, the one
// installed ("" for none), the version given on the command, and what a case
// changes in the world before the run.
type upProject struct {
	lists     []string
	pin, lock string
	installed string
	given     string
	hash      string // the content hash given on the command
	run       string // the run's id, "dry-run" when ""
	book      bool   // the folder holds a rulebook of its own
	withdrawn string // the source's list, noneOut when ""
	git       bool   // the source is a git repository, its tags annotated
	// places is the text of the file each version places in the project, by
	// version; one with none places nothing.
	places map[string]string
	// logs is the changelog.json of each version, by version; one with none, or
	// with "", ships none.
	logs map[string]string
	// spoil changes the manifest of the plugin that places it, each old text
	// to the new one after it.
	spoil []string
	// bare leaves presetIn to join no stand-in: no plugin of the tool is there.
	bare bool
	// ships adds files to every release.
	ships func(files map[string]string)
	// files are laid over the project's own, and one that is "" is left out.
	files map[string]string
	plant func(t *testing.T, w *porttest.World, pl *porttest.StandinPlugin)
	// ask changes what the run is asked with.
	ask func(a *coreapi.ProjectAsk)
}

// upRelease is the files of the stand-in's release version, as its source
// holds them and a package manager installs them.
func upRelease(t *testing.T, version string) map[string]string {
	t.Helper()
	b := standIn(t)
	if n := strings.Count(b, `"version": "0.9.0"`); n != 1 {
		t.Fatalf("the stand-in book names its version %d times, want 1", n)
	}
	return map[string]string{
		format.RulebookFile: releaseJSON(strings.ReplaceAll(b, `"version": "0.9.0"`, `"version": "`+version+`"`)),
		"package.json":      "{\"name\":\"@example/rulebook\",\"version\":\"" + version + "\"}\n",
	}
}

// release is the files of release version as u's source holds them.
func (u upProject) release(t *testing.T, version string) map[string]string {
	t.Helper()
	files := upRelease(t, version)
	if text, ok := u.places[version]; ok {
		shipsPlugin(t, files, "standin", places, u.spoil...)
		files["presets/standin/standin.conf"] = text
	}
	if u.ships != nil {
		u.ships(files)
	}
	if log := u.logs[version]; log != "" {
		files[coreapi.FolderChangelog] = log
	}
	return files
}

// upPin is the pin of release version of the stand-in.
func upPin(version string) string {
	return "{\n  \"format\": 1,\n  \"rulebooks\": [\n    {\n      \"name\": \"fixture-parent\",\n      \"source\": \"" + upFrom +
		"\",\n      \"version\": \"" + version + "\"\n    }\n  ],\n  \"tags\": [\n    \"part:base\"\n  ]\n}\n"
}

// upLockOf is the lock of release version whose files are files and whose
// fingerprint is sum.
func upLockOf(version, sum string, files map[string]string) string {
	var list []string
	for _, p := range slices.Sorted(maps.Keys(files)) {
		list = append(list, `{"digest":"`+digest.Prefixed([]byte(files[p]))+`","path":"`+p+`"}`)
	}
	var rows []string
	shipped := shippedIn(files)
	for _, ref := range slices.SortedFunc(maps.Keys(shipped), func(a, b model.PluginRef) int { return strings.Compare(a.Name, b.Name) }) {
		rows = append(rows, `{"digest":"`+string(pluginbundle.BundleOf(shipped[ref]).Read)+`","name":"`+ref.Name+`","version":"`+ref.Version+`"}`)
	}
	return `{"format":5,"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},"rulebooks":[{"commit":"","files":[` + strings.Join(list, ",") + `],"fingerprint":"` + sum + `","package":"","plugins":[` + strings.Join(rows, ",") + `],"release":"fixture-parent","version":"` + version + `"}],"tools":[],"written":[]}` + "\n"
}

// upgradedLock is upLockOf for a lock an upgrade from the release at from wrote.
func upgradedLock(from, version, sum string, files map[string]string) string {
	const release = `"release":"fixture-parent"`
	return strings.Replace(upLockOf(version, sum, files), release, `"provenance":{"from":{`+release+`,"version":"`+from+`"},"map":"","on":"2026-11-22","to":{`+release+`,"version":"`+version+`"}},`+release, 1)
}

// withFile is files with data at p.
func withFile(files map[string]string, p, data string) map[string]string {
	files[p] = data
	return files
}

// upgraded runs the upgrade of u's project and answers the world, the plan,
// the refusal and the error, each as the run gave it. A run that plans is one
// whose plan was made.
func upgraded(t *testing.T, u upProject) (*porttest.World, model.Plan, *model.Refusal, error) {
	t.Helper()
	w := upWorld(t, u)
	ch, r, err := upgradeIn(t, w, u)
	if r != nil || err != nil {
		if ch != nil {
			t.Fatalf("Upgrade answers a change beside %v, %v", r, err)
		}
		return w, model.Plan{}, r, err
	}
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	return w, out.Plan, nil, nil
}

// builtFor is u whose releases ship the plugin that builds the placed file,
// installed in the project and, for version, approved on this machine. It is
// called before anything reads a release of u: the plugin is part of its bytes.
func builtFor(u upProject, version string) upProject {
	u.spoil = mergesOwn()
	plant := u.plant
	u.plant = func(t *testing.T, w *porttest.World, p *porttest.StandinPlugin) {
		t.Helper()
		if plant != nil {
			plant(t, w, p)
		}
		joins(w, rootOf(t, w))
		approvesShipped(w, u.release(t, version))
	}
	return u
}

// upWorld is a world that holds u's project and its source.
func upWorld(t *testing.T, u upProject) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	readStandIns(w)
	w.Instant(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	w.SeedSchemas("v3/document-changelog.schema.json", "v3/history.schema.json")
	w.SeedAssets(realContractSchemas(t))
	for _, v := range u.lists {
		if u.git {
			w.SeedAnnotatedRelease(upFrom, "v"+v, "fixture-parent", u.release(t, v))
		} else {
			w.SeedFolderRelease(upFrom, "v"+v, u.release(t, v))
		}
	}
	list := u.withdrawn
	if list == "" {
		list = noneOut
	}
	w.CommitTip(upFrom, "withdrawn.json", jsonLine(list))
	w.Seed(releasesCache, nil)
	files := map[string]string{".git": "gitdir: elsewhere\n", pinFile: upPin(u.pin)}
	if u.lock != "" {
		r := u.release(t, u.lock)
		files[upLock] = upLockOf(u.lock, porttest.TreeSum(r), r)
	}
	if u.installed != "" {
		maps.Copy(files, below(installedAt, u.release(t, u.installed)))
	}
	for p, data := range u.files {
		if data == "" {
			delete(files, p)
			continue
		}
		files[p] = data
	}
	root := w.Seed(upRepo, files)
	w.SeedRepo(root, porttest.Repo{})
	pl := servedBy(w, root, "b-lint", "1.0.0", "lint-b")
	from := "node_modules"
	pl.Facts.ResolveFrom = &from
	pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	if u.plant != nil {
		u.plant(t, w, pl)
	}
	return w
}

// world is u's project and what a run in it is asked with.
func (u upProject) world(t *testing.T) (*porttest.World, model.Root, coreapi.ProjectAsk) {
	t.Helper()
	w := upWorld(t, u)
	return w, model.Root(upRepo), u.asked(w)
}

// asked is what a run in u's project in w is asked with.
func (u upProject) asked(w *porttest.World) coreapi.ProjectAsk {
	p, root := w.Ports(), model.Root(upRepo)
	ask := coreapi.ProjectAsk{
		Files:       coreapi.ProjectNames{Lock: upLock, State: upState, Waivers: upWaivers},
		OpenHistory: func() (port.History, error) { return p.History, nil },
		Plugins:     coreapi.AuditPlugins{Plugins: p.Plugins, Root: root},
		Releases:    coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true},
	}
	if u.ask != nil {
		u.ask(&ask)
	}
	return ask
}

// upgradeIn asks for the upgrade of u's project in w.
func upgradeIn(t *testing.T, w *porttest.World, u upProject) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	return upgradeWith(t, w.Ports(), w, u)
}

// upgradeWith is upgradeIn through the ports p.
func upgradeWith(t *testing.T, p port.Ports, w *porttest.World, u upProject) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	return coreapi.Upgrade(t.Context(), p, model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: cmp.Or(u.run, "dry-run")},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, InRulebook: u.book, Version: u.given, ContentHash: u.hash, Project: u.asked(w)})
}

// changesOf is the lines of the plan's first section, what changes.
func changesOf(t *testing.T, p model.Plan) []string {
	t.Helper()
	for _, s := range p.Sections {
		if s.Title == project.UpgradeChanges {
			return s.Lines
		}
	}
	t.Fatalf("the plan has no section %q: %+v", project.UpgradeChanges, p)
	return nil
}

// TestAnUpgradeChoosesItsTarget: the target is the installed build's version,
// else the one given on the command, else a pin ahead of the lock, else the
// newest the source lists that is not withdrawn; the plan says which, moves
// the pin with the lock when the pin names another release, and names a newer
// release the source lists in one line, whichever way the target was chosen.
//
// Risk: a project with nothing installed never learns of a release, or a
// release nobody chose is planned past the one somebody did. Planted: each
// branch of choose taken out, the newest put before the moved pin, and
// the line of a newer release dropped.
func TestAnUpgradeChoosesItsTarget(t *testing.T) {
	t.Parallel()
	all := []string{"1.0.0", "1.2.0", "1.10.0"}
	for name, c := range map[string]struct {
		u         upProject
		to        string
		says      string
		newer     bool // the plan names 1.10.0 as a newer release
		pinStands bool
	}{
		"nothing installed, the newest of a folder": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0"}, to: "1.10.0", says: "the newest the source lists"},
		"nothing installed, the newest of a git source": {
			u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", git: true}, to: "1.10.0", says: "the newest the source lists"},
		"the newest withdrawn, the one before it": {
			u:  upProject{lists: all, pin: "1.0.0", lock: "1.0.0", withdrawn: "format: 1\nwithdrawn:\n  - release: 1.10.0\n    reason: a rule that refuses good code\n    date: 2026-11-20\n"},
			to: "1.2.0", says: "the newest the source lists"},
		"a version given":                     {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", given: "1.2.0"}, to: "1.2.0", says: "given on the command", newer: true},
		"a build installed":                   {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0"}, to: "1.2.0", says: "installed at " + installedAt, newer: true},
		"a build installed, the same given":   {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0", given: "1.2.0"}, to: "1.2.0", says: "installed at " + installedAt, newer: true},
		"a build installed, the pin moved":    {u: upProject{lists: all, pin: "1.2.0", lock: "1.0.0", installed: "1.2.0"}, to: "1.2.0", says: "installed at " + installedAt, newer: true, pinStands: true},
		"the pin moved, a newer one listed":   {u: upProject{lists: all, pin: "1.2.0", lock: "1.0.0"}, to: "1.2.0", says: "the release " + pinFile + " names", newer: true, pinStands: true},
		"a version given over a moved pin":    {u: upProject{lists: all, pin: "1.2.0", lock: "1.0.0", given: "1.10.0"}, to: "1.10.0", says: "given on the command"},
		"a version given over a pin put back": {u: upProject{lists: append([]string{"0.9.0"}, all...), pin: "0.9.0", lock: "1.0.0", given: "1.2.0"}, to: "1.2.0", says: "given on the command", newer: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, plan, r, err := upgraded(t, c.u)
			if r != nil || err != nil {
				t.Fatalf("got %+v, %v; want a plan", r, err)
			}
			lines := changesOf(t, plan)
			if want := "the lock moves from release 1.0.0 to " + c.to + " of fixture-parent"; !strings.HasPrefix(lines[0], want) {
				t.Errorf("the plan begins %q, want %q", lines[0], want)
			}
			all := strings.Join(lines, "\n")
			if !strings.Contains(all, c.says) {
				t.Errorf("the plan does not say how its target was chosen, %q:\n%s", c.says, all)
			}
			if got := strings.Contains(all, "the source lists release 1.10.0, newer than "+c.to); got != c.newer {
				t.Errorf("the plan names a newer release: %v, want %v:\n%s", got, c.newer, all)
			}
			sum := porttest.TreeSum(upRelease(t, c.to))
			want := []model.Change{{Entity: "lock", Field: "release", Before: "1.0.0", After: c.to}}
			if !c.pinStands {
				want = append(want, model.Change{Entity: "pin", Field: "version", Before: c.u.pin, After: c.to})
			}
			behind := "which its tag does not state: it rests on your word"
			if c.u.git {
				behind = "which its tag states"
			}
			if !strings.Contains(all, sum+", "+behind) {
				t.Errorf("the plan does not say the hash %s, %s:\n%s", sum, behind, all)
			}
			// the project has no .gitignore of the state file, so the move writes it
			want = append(want, model.Change{Entity: "file:.gragas/.gitignore", Field: "content", After: "git does not take this machine's state file, state.json, holds.json, which check makes, or the folder runs/"})
			want = append(want, model.Change{Entity: "file:.gragas/.gitattributes", Field: "content", After: "git checks out gragas's records with LF line ends"})
			if !slices.Equal(plan.Delta.Changes, want) {
				t.Errorf("the delta is %+v, want %+v", plan.Delta.Changes, want)
			}
			if n := len(w.Writes); n != 0 {
				t.Errorf("the plan wrote %d files", n)
			}
		})
	}
}

// TestAnUpgradeRefusesATarget: each target an upgrade will not plan ends on
// its word, says what it saw and names the way out, and is no plan.
//
// Risk: a release planned that nobody installed or that was taken back, or one
// whose files are not the ones a record of the project holds. Planted: each
// refusal of upgradeRead taken out by hand.
func TestAnUpgradeRefusesATarget(t *testing.T) {
	t.Parallel()
	all := []string{"1.0.0", "1.2.0", "1.3.0"}
	out12 := "format: 1\nwithdrawn:\n  - release: 1.2.0\n    reason: a rule that refuses good code\n    date: 2026-11-20\n"
	other := "t2:" + strings.Repeat("0", 64)
	installed := installedAt + "/" + format.RulebookFile
	for name, c := range map[string]struct {
		u    upProject
		word model.Word
		says []string
		hint string
	}{
		"installed, another given": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0", given: "1.3.0"},
			word: model.Refused, says: []string{"1.2.0", "1.3.0", installedAt}, hint: "install release 1.3.0 with the project's package manager and run again, or leave the version out"},
		"installed, the pin moved elsewhere": {u: upProject{lists: all, pin: "1.3.0", lock: "1.0.0", installed: "1.2.0"},
			word: model.Refused, says: []string{"1.2.0", "1.3.0", installedAt, pinFile}, hint: "install release 1.3.0 with the project's package manager"},
		"installed at the lock, the pin moved": {u: upProject{lists: all, pin: "1.3.0", lock: "1.0.0", installed: "1.0.0"},
			word: model.Refused, says: []string{"1.0.0", "1.3.0"}, hint: "install release 1.3.0 with the project's package manager"},
		"two builds at two versions": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0",
			files: withFile(below("sub/"+installedAt, upRelease(t, "1.3.0")), "sub/"+upManifest, jsonLine("format: 1\nparts: [base]\n")),
			ask:   func(a *coreapi.ProjectAsk) { a.Files.Manifest, a.OpenHistory = upManifest, nil }}, word: model.Refused, says: []string{"1.2.0", "1.3.0", "sub/" + installedAt}, hint: "at one version"},
		"withdrawn, installed": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0", withdrawn: out12},
			word: model.Refused, says: []string{"release 1.2.0 is withdrawn", "refuses good code"}, hint: "install"},
		"withdrawn, given": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", given: "1.2.0", withdrawn: out12},
			word: model.Refused, says: []string{"release 1.2.0 is withdrawn", "refuses good code"}, hint: "--to"},
		"withdrawn, the pin moved": {u: upProject{lists: all, pin: "1.2.0", lock: "1.0.0", withdrawn: out12},
			word: model.Refused, says: []string{"release 1.2.0 is withdrawn", "refuses good code"}, hint: "--to"},
		"older, installed": {u: upProject{lists: all, pin: "1.2.0", lock: "1.2.0", installed: "1.0.0"},
			word: model.Refused, says: []string{"an upgrade moves a project forward"}, hint: "gragas status"},
		"older, given": {u: upProject{lists: all, pin: "1.2.0", lock: "1.2.0", given: "1.0.0"},
			word: model.Refused, says: []string{"an upgrade moves a project forward"}, hint: "gragas status"},
		"older, the pin put back": {u: upProject{lists: all, pin: "1.0.0", lock: "1.2.0"},
			word: model.Refused, says: []string{"an upgrade moves a project forward"}, hint: "gragas status"},
		"given, no version": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", given: "../1.2.0"},
			word: model.Refused, says: []string{"not a version"}, hint: "as 1.2.0"},
		"given, not listed": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", given: "1.2.9"},
			word: model.Refused, says: []string{"lists no release 1.2.9"}, hint: "--to"},
		"the lock's given, the pin moved": {u: upProject{lists: all, pin: "1.2.0", lock: "1.0.0", given: "1.0.0"},
			word: model.Refused, says: []string{upLock, "1.0.0", pinFile + " names release 1.2.0"}, hint: "leave the version out"},
		"no lock": {u: upProject{lists: all, pin: "1.0.0"}, word: model.NotReady, says: []string{upLock}, hint: project.InitLine},
		"no lock, the pin at the source": {u: upProject{lists: all, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.1.0")},
			plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.SeedFolderRelease(upFrom, "v1.1.0", sourceTree())
			}}, word: model.NotReady, says: []string{"release 1.1.0 of fixture-parent", pinFile, release.NoTable}, hint: project.InitLine},
		"no lock, the release not there": {u: upProject{lists: all, pin: "1.0.0", files: map[string]string{pinFile: upPin("1.0.9")}},
			word: model.NotReady, says: []string{upLock}, hint: project.InitLine},
		"a hash that differs from the lock's": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.0.0",
			files: map[string]string{upLock: upLockOf("1.0.0", other, upRelease(t, "1.0.0"))}},
			word: model.Refused, says: []string{"hash-mismatch", other, upLock}, hint: "put " + upLock + " back"},
		"a file digest that differs from the lock's": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0",
			files: map[string]string{upLock: upLockOf("1.0.0", porttest.TreeSum(upRelease(t, "1.0.0")), upRelease(t, "1.2.0"))}},
			word: model.Refused, says: []string{"not held to the lock"}, hint: "gragas status"},
		"a tag whose message gives another hash": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", git: true,
			plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.SeedTag(upFrom, "v1.3.0", strings.Repeat("a", 40), porttest.TagMessage("fixture-parent", "1.3.0", other))
			}}, word: model.Refused, says: []string{"hash-mismatch", other}, hint: "maintainer of fixture-parent"},
		"a release of another rulebook": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", plant: func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			f := upRelease(t, "1.3.0")
			f[format.RulebookFile] = strings.Replace(f[format.RulebookFile], `"name": "fixture-parent"`, `"name": "other"`, 1)
			w.SeedFolderRelease(upFrom, "v1.3.0", f)
		}}, word: model.Refused, says: []string{"is the rulebook other"}, hint: "maintainer of fixture-parent"},
		"a release of another version": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", plant: func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			w.SeedFolderRelease(upFrom, "v1.3.0", upRelease(t, "1.2.0"))
		}}, word: model.Refused, says: []string{"as release 1.3.0", "fixture-parent 1.2.0"}, hint: "maintainer of fixture-parent"},
		"an installed file edited": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0", files: map[string]string{installed: "{}\n"}},
			word: model.Refused, says: []string{installed, "release 1.2.0 holds sha256:"}, hint: "install release 1.2.0 again"},
		"an installed file gone": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0", files: map[string]string{installed: ""}},
			word: model.Refused, says: []string{installed, "is gone"}, hint: "install release 1.2.0 again"},
		"an installed file edited, at the lock": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.0.0", files: map[string]string{installed: "{}\n"}},
			word: model.Refused, says: []string{installed}, hint: "install release 1.0.0 again"},
		"an installed file led out": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0", files: map[string]string{installed: ""},
			plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.Link(model.Root(upRepo), installed, "../../../../elsewhere.json")
			}}, word: model.Refused, says: []string{"leads out of the project"}, hint: "install release 1.2.0 again"},
		"an installed build led out": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.Link(model.Root(upRepo), installedAt, "../../../elsewhere")
		}}, word: model.Refused, says: []string{"leads out of the project"}, hint: "package manager"},
		"an installed build with no version": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.2.0",
			files: map[string]string{installedAt + "/package.json": "{\"name\":\"@example/rulebook\"}\n"}},
			word: model.Refused, says: []string{installedAt, "gives no version"}, hint: "package manager"},
		"a list that takes a withdrawal back": {u: upProject{lists: all, pin: "1.0.0", lock: "1.0.0",
			files: map[string]string{upState: jsonLine("format: 2\nwithdrawn:\n  - {source: " + upFrom + ", read: \"2026-11-01\", releases: [1.3.0]}\n")}},
			word: model.Refused, says: []string{"no longer withdraws 1.3.0"}, hint: "maintainer of fixture-parent"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, r, err := upgraded(t, c.u)
			if err != nil || r == nil {
				t.Fatalf("got %+v, %v; want a run that ends %s", r, err, c.word)
			}
			if r.Word() != c.word || !strings.Contains(r.Hint(), c.hint) {
				t.Errorf("ends %s with %q, want %s with %q", r.Word(), r.Hint(), c.word, c.hint)
			}
			for _, s := range c.says {
				if !strings.Contains(r.Observed(), s) {
					t.Errorf("says %q, want it to say %q", r.Observed(), s)
				}
			}
			if n := len(w.Writes); n != 0 {
				t.Errorf("the refused run wrote %d files", n)
			}
		})
	}
}

// TestAnUpgradeWithNothingNewerIsDone: a lock at the newest release the source
// lists, or at the target installed or given, is nothing to upgrade, and a
// newer release the source lists is named. A list that this machine does not
// own is not held against the source's.
//
// Risk: a run that says "done" and hides a release that is out. Planted: the
// line of a newer release dropped from atLock, and the tracked file read.
func TestAnUpgradeWithNothingNewerIsDone(t *testing.T) {
	t.Parallel()
	all := []string{"1.0.0", "1.2.0"}
	tracked := jsonLine("format: 2\nwithdrawn:\n  - {source: " + upFrom + ", read: \"2026-11-01\", releases: [1.0.0]}\n")
	for name, c := range map[string]struct {
		u    upProject
		says []string
	}{
		"at the newest":            {upProject{lists: all, pin: "1.2.0", lock: "1.2.0"}, []string{"nothing to upgrade", "none newer"}},
		"the newest withdrawn":     {upProject{lists: all, pin: "1.0.0", lock: "1.0.0", withdrawn: "format: 1\nwithdrawn:\n  - {release: 1.2.0, reason: bad, date: 2026-11-20}\n"}, []string{"nothing to upgrade", "none newer"}},
		"the lock's own withdrawn": {upProject{lists: all, pin: "1.2.0", lock: "1.2.0", withdrawn: "format: 1\nwithdrawn:\n  - {release: 1.2.0, reason: bad, date: 2026-11-20}\n"}, []string{"nothing to upgrade", "release 1.2.0 is withdrawn"}},
		"installed at the lock":    {upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.0.0"}, []string{"nothing to upgrade", "the source lists release 1.2.0, newer than 1.0.0"}},
		"a list git tracks names a withdrawal": {upProject{lists: all, pin: "1.2.0", lock: "1.2.0", files: map[string]string{upState: tracked},
			plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.SeedRepo(model.Root(upRepo), porttest.Repo{Index: map[string]string{upState: tracked}})
			}}, []string{"nothing to upgrade", "none newer"}},
		"given the lock's": {upProject{lists: all, pin: "1.0.0", lock: "1.0.0", given: "1.0.0"}, []string{"nothing to upgrade", "the source lists release 1.2.0, newer than 1.0.0"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, r, err := upgraded(t, c.u)
			if r != nil || !errors.Is(err, coreapi.ErrNothingToUpgrade) {
				t.Fatalf("got %+v, %v; want nothing to upgrade", r, err)
			}
			for _, s := range c.says {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("says %q, want it to say %q", err, s)
				}
			}
		})
	}
}

// TestAnUpgradeThatCannotReadIsNotReady: a source out of reach, a run with no
// git, and plugins that cannot be asked where a build lies each end not ready,
// with a build installed or a version given too, since what the source lists
// and withdraws is not known.
//
// Risk: a release planned that is withdrawn, or that is not the one installed,
// because the run could not know. Planted: a cached list taken for a live one,
// and an error of installLocates read as no build.
func TestAnUpgradeThatCannotReadIsNotReady(t *testing.T) {
	t.Parallel()
	all := []string{"1.0.0", "1.2.0"}
	down := func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) { w.Unreachable(upFrom) }
	kept := func(t *testing.T, w *porttest.World, pl *porttest.StandinPlugin) {
		t.Helper()
		if _, err := w.Ports().Medium.Withdrawn(t.Context(), upFrom); err != nil {
			t.Fatal(err)
		}
		down(t, w, pl)
	}
	for name, u := range map[string]upProject{
		"out of reach":                      {plant: down},
		"out of reach, a list kept":         {plant: kept},
		"out of reach, a build installed":   {plant: kept, installed: "1.2.0"},
		"out of reach, a version given":     {plant: kept, given: "1.2.0"},
		"no git":                            {plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) { w.RemoteMissing() }},
		"a plugin that does not open":       {plant: func(_ *testing.T, _ *porttest.World, pl *porttest.StandinPlugin) { pl.OpenErr = port.ErrNotApproved }},
		"no plugin given to ask":            {ask: func(a *coreapi.ProjectAsk) { a.Plugins = coreapi.AuditPlugins{} }},
		"a state file of a newer format":    {files: map[string]string{upState: jsonLine("format: 99\n")}},
		"a cache that no release is put in": {ask: func(a *coreapi.ProjectAsk) { a.Releases.Cache = "" }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u.lists, u.pin, u.lock = all, "1.0.0", "1.0.0"
			_, _, r, err := upgraded(t, u)
			_, byPlugin := coreapi.PluginNext(err)
			switch {
			case r != nil && r.Word() == model.NotReady:
			case r == nil && (byPlugin || errors.Is(err, coreapi.ErrNotReady)):
			default:
				t.Fatalf("got %+v, %v; want not ready", r, err)
			}
		})
	}
}

// TestAnUpgradeHoldsBackAPrivateRulebooksReason: the reason of a withdrawal is
// a text of the rulebook, so a pin that does not say private is not told it.
//
// Risk: the source's list is quoted whoever asks. Planted: the list as read.
func TestAnUpgradeHoldsBackAPrivateRulebooksReason(t *testing.T) {
	t.Parallel()
	const reason = "a rule that refuses good code"
	_, _, r, err := upgraded(t, upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.2.0", lock: "1.0.0",
		withdrawn: "format: 1\nwithdrawn:\n  - release: 1.2.0\n    reason: " + reason + "\n    date: 2026-11-20\n",
		ships: func(files map[string]string) {
			// the identity's version, which is spaced; the bundle's own is not
			files[format.RulebookFile] = strings.Replace(files[format.RulebookFile], `"version": `, `"private": true, "version": `, 1)
		}})
	if err != nil || r == nil {
		t.Fatalf("got %+v, %v; want a refusal", r, err)
	}
	if said := r.Observed(); strings.Contains(said, reason) || !strings.Contains(said, model.HeldText) {
		t.Errorf("says %q, want %q and no reason", said, model.HeldText)
	}
}
