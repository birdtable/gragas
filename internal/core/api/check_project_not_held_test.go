package coreapi_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// startingLine is a run line that starts a file of the installed release.
const startingLine = "runner node_modules/{build}/checks/start.x --table {table}"

// startedRelease are the files of release 1.0.0 whose line is startingLine.
func startedRelease() map[string]string {
	files := installedFiles("1.0.0")
	files["checks/start.x"], files["checkers.jsonl"] = "start\n", "{}\n"
	return files
}

// tabledWorld is installedWorld at a pinned release 1.0.0, with a rule of lint-b
// in play, whose opened plugin has startingLine, and with files in the project.
// book are files the release holds besides.
func tabledWorld(t *testing.T, files, book map[string]string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	w, l, a := installedWorld(t, true, files)
	all := releaseBook(testedAt("0.1.0"), "k")
	all["language/go/rules/errors.yaml"] = goRules(rule("go.errors.1", "active", "lint-a", "k"), rule("go.errors.2", "active", "lint-b", "k"))
	all["package.json"] = installedFiles("1.0.0")["package.json"]
	maps.Copy(all, book)
	w.Seed(string(w.book), all)
	line, from := startingLine, "node_modules"
	pl := servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-b")
	pl.Facts.ResolveFrom = &from
	pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	pl.Facts.Wiring = &plugin.Wiring{RunLine: &line}
	l.Records.Lock.Files = nil
	for p, data := range startedRelease() {
		l.Records.Lock.Files = append(l.Records.Lock.Files, model.LockFile{Path: p, Digest: digest.Prefixed([]byte(data))})
	}
	slices.SortFunc(l.Records.Lock.Files, func(a, b model.LockFile) int { return strings.Compare(a.Path, b.Path) })
	l.Pin.Version = "1.0.0"
	walkedPin(t, w, &l)
	return w, l, a
}

// TestAReleaseNotHeldEndsCheckWhereTheTableIsRun: where a tool with a rule in
// play starts a file of the installed release in CI, a check that could not hold
// that copy to the lock is one release-not-held at the lock, which fails. The
// copy is there and as the release has it in each case, so nothing else says it.
//
// Risk: CI starts a file nothing held, in the step after a check that passed.
// Planted: notHeld made to answer "" loses each row; its pin case taken out loses
// the folder's.
func TestAReleaseNotHeldEndsCheckWhereTheTableIsRun(t *testing.T) {
	t.Parallel()
	shipped := map[string]string{"plugins/lint-b/1.0.0/plugin.json": coreapi.TabledManifest("lint-b")}
	for name, c := range map[string]struct {
		book   map[string]string
		change func(projWorld, *project.Loaded, *coreapi.ProjectAsk)
		says   string // "" where the copy was held
	}{
		"held": {book: shipped},
		"no lock": {says: "the project has no lock of a release",
			change: func(_ projWorld, l *project.Loaded, _ *coreapi.ProjectAsk) { l.Records.Lock = nil }},
		"a folder's pin beside a lock left over": {says: "the pin names a folder",
			change: func(_ projWorld, l *project.Loaded, _ *coreapi.ProjectAsk) {
				l.Pin.Version, l.Sum = "", model.TreeSum{}
			}},
		"no plugins": {book: shipped, says: "this run holds no plugin",
			change: func(_ projWorld, _ *project.Loaded, a *coreapi.ProjectAsk) { a.Plugins = coreapi.AuditPlugins{} }},
		"a plugin that does not open": {book: shipped, says: "the plugin does not open",
			change: func(w projWorld, l *project.Loaded, _ *coreapi.ProjectAsk) {
				servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-b").OpenErr = errors.New("the plugin does not open")
			}},
		"no plugin of the tool": {book: shipped, says: "no approved plugin of it was opened",
			change: func(w projWorld, l *project.Loaded, _ *coreapi.ProjectAsk) {
				servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-c")
			}},
		"no row of the started file": {says: "the lock of release 1.0.0 holds no checks/start.x", change: withoutRow("checks/start.x")},
		"no row of the table":        {says: "the lock of release 1.0.0 holds no checkers.jsonl", change: withoutRow("checkers.jsonl")},
		"a shipped manifest that is not read": {says: "its line is not known",
			book: map[string]string{"plugins/lint-b/1.0.0/plugin.json": "{\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := tabledWorld(t, below(installedAt, startedRelease()), c.book)
			if c.change != nil {
				c.change(w, &l, &a)
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateReleaseNotHeld)
			if c.says == "" {
				if len(f) != 0 {
					t.Errorf("findings = %+v, want none that the release was not held", f)
				}
				return
			}
			if len(f) != 1 || f[0].File != ".gragas/lock.json" || !strings.Contains(f[0].Msg, "for the CI line of lint-b: ") || !strings.Contains(f[0].Msg, c.says) || f[0].Fix == "" {
				t.Fatalf("findings = %+v, want one at the lock for lint-b saying %q, with a fix", f, c.says)
			}
			if !f[0].Fails() || f[0].Rule != "" {
				t.Errorf("finding = %+v, want one that fails and names no rule", f[0])
			}
		})
	}
}

// withoutRow takes the row of file out of the lock.
func withoutRow(file string) func(projWorld, *project.Loaded, *coreapi.ProjectAsk) {
	return func(_ projWorld, l *project.Loaded, _ *coreapi.ProjectAsk) {
		l.Records.Lock.Files = slices.DeleteFunc(l.Records.Lock.Files, func(f model.LockFile) bool { return f.Path == file })
	}
}

// TestAReleaseNotHeldIsOnlySaidWhereNoTableIsRun: with no lock and no tool whose
// line starts a file of the release, check says nothing of a release not held.
//
// Risk: a project that runs no such line is stopped for a copy it never starts.
// Planted: the takesTable test taken out of notHeldRuns finds one for lint-b.
func TestAReleaseNotHeldIsOnlySaidWhereNoTableIsRun(t *testing.T) {
	t.Parallel()
	w, l, a := tabledWorld(t, nil, nil)
	servedAs(w, l.Root, true, false)
	l.Records.Lock = nil
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateReleaseNotHeld); len(f) != 0 {
		t.Errorf("findings = %+v, want none where no line runs a table", f)
	}
}

// TestNothingClearsAReleaseNotHeld: a waiver, an exemption or a baseline of each
// rule in play leaves the finding, and those of the copy the line runs, and each
// still fails.
//
// Risk: a waiver of one rule lets CI start a file nothing held. Planted: the
// finding left out where a waiver is on record.
func TestNothingClearsAReleaseNotHeld(t *testing.T) {
	t.Parallel()
	edited, moved := startedRelease(), startedRelease()
	edited["checks/start.x"] = "other\n"
	moved["package.json"] = installedFiles("1.1.0")["package.json"]
	rules := map[string]string{"go.errors.1": "lint-a", "go.errors.2": "lint-b"}
	exempt := exemptYAML + strings.TrimPrefix(strings.NewReplacer("id: a", "id: b", "go.errors.1", "go.errors.2").Replace(exemptYAML), "exemptions:\n")
	for name, clear := range map[string]func(files map[string]string, r *project.Records, skips *[]model.Skip){
		"a waiver": func(_ map[string]string, _ *project.Records, skips *[]model.Skip) {
			for id := range rules {
				*skips = append(*skips, model.Skip{Rule: id, Reason: "Why.", Until: "2099-01-01", Owner: "o"})
			}
		},
		"an exemption": func(files map[string]string, _ *project.Records, _ *[]model.Skip) {
			files["gate/exemptions.yaml"] = exempt
		},
		"a baseline": func(_ map[string]string, r *project.Records, _ *[]model.Skip) {
			for id, tool := range rules {
				r.Baselines.Baselines = append(r.Baselines.Baselines, model.Baseline{ID: "b-" + id, Rule: id, Tool: tool, Count: 9, Owner: "o", ZeroBy: "2099-01-01"})
			}
		},
	} {
		for kind, c := range map[model.GateKind]struct {
			copied map[string]string
			unlock bool
		}{
			model.GateReleaseNotHeld:       {startedRelease(), true},
			model.GateInstalledFileDiffers: {edited, false},
			model.GateUpgradeOwed:          {moved, false},
		} {
			t.Run(name+", "+string(kind), func(t *testing.T) {
				t.Parallel()
				files, records := below(installedAt, c.copied), project.Records{}
				var skips []model.Skip
				clear(files, &records, &skips)
				w, l, a := tabledWorld(t, files, nil)
				l.Pin.Skips, l.Records.Baselines = skips, records.Baselines
				if c.unlock {
					l.Records.Lock = nil
				}
				got, err := checkIn(t, w, l, a)
				if err != nil {
					t.Fatal(err)
				}
				if f := ofKind(got, kind); len(f) != 1 || !f[0].Fails() {
					t.Errorf("findings = %+v, want one of %s, which fails", got.Findings, kind)
				}
				for _, refused := range []model.GateKind{model.GateExemption, model.GateOrphanedWaiver, model.GateBaselineGrown} {
					if f := ofKind(got, refused); len(f) != 0 {
						t.Errorf("findings = %+v, want the record taken", f)
					}
				}
			})
		}
	}
}

// TestTheCopyTheLineRunsIsHeldToTheLock: the copy a CI line runs is held like any
// other: its started file edited is a file that differs, and a copy of another
// release an upgrade owed. Each fails, and neither is called not held.
//
// Risk: the file CI starts is edited where it is installed, and check passes.
// Planted: heldInstalled of a copy left out of installedChecks loses the edit.
func TestTheCopyTheLineRunsIsHeldToTheLock(t *testing.T) {
	t.Parallel()
	edited, moved := startedRelease(), startedRelease()
	edited["checks/start.x"] = "other\n"
	moved["package.json"] = installedFiles("1.1.0")["package.json"]
	for name, c := range map[string]struct {
		files map[string]string
		kind  model.GateKind
		at    string
	}{
		"the started file edited": {edited, model.GateInstalledFileDiffers, installedAt + "/checks/start.x"},
		"another release":         {moved, model.GateUpgradeOwed, installedAt + "/package.json"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := tabledWorld(t, below(installedAt, c.files), nil)
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if f := ofKind(got, c.kind); len(f) != 1 || f[0].File != c.at || !f[0].Fails() {
				t.Errorf("findings = %+v, want one of %s at %s, which fails", got.Findings, c.kind, c.at)
			}
			if f := ofKind(got, model.GateReleaseNotHeld); len(f) != 0 {
				t.Errorf("findings = %+v, want none that the copy was not held", f)
			}
		})
	}
}

// TestTheCopyInTheProjectsFolderIsHeldBesideEachPackages: in a project of two
// packages with a good copy each, the copy in the project's own folder, which a
// CI line run there starts, is held as well: edited, it is a file that differs.
//
// Risk: each package's copy is held, and the one CI runs is not.
func TestTheCopyInTheProjectsFolderIsHeldBesideEachPackages(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]bool{"as released": false, "edited": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own := startedRelease()
			var want []string
			if edit {
				own["checks/start.x"], want = "other\n", []string{installedAt + "/checks/start.x"}
			}
			packages := map[string]string{"apps/one/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"), "apps/two/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n")}
			files := below(installedAt, own)
			for _, part := range []map[string]string{packages, below("apps/one/"+installedAt, startedRelease()), below("apps/two/"+installedAt, startedRelease())} {
				maps.Copy(files, part)
			}
			w, l, a := tabledWorld(t, files, nil)
			l.Folder = ""
			a.Files.Manifest = ".gragas/manifest.json"
			a.OpenHistory = tracked(t, w, l, packages).OpenHistory
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var differs []string
			for _, f := range ofKind(got, model.GateInstalledFileDiffers) {
				differs = append(differs, f.File)
			}
			if !slices.Equal(differs, want) {
				t.Errorf("files that differ %v, want %v; findings %+v", differs, want, got.Findings)
			}
			if f := ofKind(got, model.GateReleaseNotHeld); len(f) != 0 {
				t.Errorf("findings = %+v, want none that the copy was not held", f)
			}
		})
	}
}

// TestNothingInstalledIsListedAndDoesNotFail: with no copy installed the line
// starts nothing: check names the tool, one that builds too, and does not fail on
// it; the rules of a tool that builds have not lost their files.
//
// Risk: a tool that builds and runs a file of the release is not named, or a
// project before its first install is stopped. Planted: the runs left out of the
// text loses the name; the runs counted as reads leaves the rule unread.
func TestNothingInstalledIsListedAndDoesNotFail(t *testing.T) {
	t.Parallel()
	w, l, a := tabledWorld(t, nil, nil)
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	f := ofKind(got, model.GateNoBuildInstalled)
	if len(f) != 1 || f[0].Fails() || !strings.Contains(f[0].Msg, "was found for lint-b") {
		t.Errorf("findings = %+v, want one that names lint-b and does not fail", got.Findings)
	}
	if n := ofKind(got, model.GateReleaseNotHeld); len(n) != 0 {
		t.Errorf("findings = %+v, want none that a copy was not held", n)
	}
	if len(got.Unread) != 0 {
		t.Errorf("unread = %v, want no rule of a tool that builds", got.Unread)
	}
}
