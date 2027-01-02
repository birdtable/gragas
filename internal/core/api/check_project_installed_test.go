package coreapi_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// installedAt is where the plugin of installedWorld says a build lies.
const installedAt = "node_modules/@example/rulebook"

// installedFiles is the release at version as a package manager installs it.
func installedFiles(version string) map[string]string {
	return map[string]string{
		"package.json":          "{\"name\":\"@example/rulebook\",\"version\":\"" + version + "\"}\n",
		format.RulebookFile:     "{\"release\":\"" + version + "\"}\n",
		"presets/lint-a/a.json": "{\"k\":\"on\"}\n",
	}
}

// installedWorld is a project whose lock holds release 1.0.0, with the files
// given, and a plugin that locates the release's package in node_modules where
// located. The release read is the package, as its build is published.
func installedWorld(t *testing.T, located bool, files map[string]string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	all := map[string]string{"a.json": "{}\n"}
	maps.Copy(all, files)
	w, l, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", all)
	book := releaseBook(testedIdentity("0.1.0"), "k")
	w.Seed(string(w.book), book)
	pl := servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-b")
	if located {
		from := "node_modules"
		pl.Facts.ResolveFrom = &from
		pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	}
	lock := &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "example", Version: "1.0.0"}}}
	for p, data := range installedFiles("1.0.0") {
		lock.Head().Files = append(lock.First().Files, model.LockFile{Path: p, Digest: digest.Prefixed([]byte(data))})
	}
	slices.SortFunc(lock.First().Files, func(a, b model.LockFile) int { return strings.Compare(a.Path, b.Path) })
	l.Records.Lock = lock
	installedRelease(t, w, &l, &a, book)
	return w, l, a
}

// installedRelease has l pin the release of book, with the files a package
// manager installs of it, but its rulebook.json, which is the book's table.
func installedRelease(t *testing.T, w projWorld, l *project.Loaded, a *coreapi.ProjectAsk, book map[string]string) {
	t.Helper()
	files := installedFiles("1.0.0")
	maps.Copy(files, book)
	heldAs(t, w, l, a, "1.0.0", files)
}

// below is files with each path below dir.
func below(dir string, files map[string]string) map[string]string {
	out := map[string]string{}
	for p, data := range files {
		out[dir+"/"+p] = data
	}
	return out
}

// TestCheckHoldsEachInstalledFileToTheLock: a clean install finds nothing; a
// file edited, gone, or led out of the project is one installed-file-differs
// at its path, which fails the check; a hard link and a link that
// stays in the project are read, and their bytes held; a file the lock does not
// name is not looked for. No case writes a file or ends the run in an error.
//
// Risk: an installed rule file edited or deleted by hand loses its enforcement
// and check passes. Planted: the digest compare taken out of heldInstalled
// loses the edited cases, its fs.ErrNotExist case skipped loses the deleted
// one, AnyName in place of LinkedName finds the linked installs, and the
// refused copies dropped passes the folder that leads out.
func TestCheckHoldsEachInstalledFileToTheLock(t *testing.T) {
	t.Parallel()
	const preset = installedAt + "/presets/lint-a/a.json"
	store := "node_modules/.store/rulebook@1.0.0"
	for name, c := range map[string]struct {
		files func() map[string]string
		plant func(w projWorld)
		at    string // the finding's file, "" for none
		says  string
	}{
		"clean": {},
		"edited": {files: func() map[string]string {
			f := below(installedAt, installedFiles("1.0.0"))
			f[preset] = "{\"k\":\"off\"}\n"
			return f
		}, at: preset, says: "and the lock holds sha256:"},
		"deleted": {files: func() map[string]string {
			f := below(installedAt, installedFiles("1.0.0"))
			delete(f, preset)
			return f
		}, at: preset, says: "is gone"},
		"a file the lock does not name": {files: func() map[string]string {
			f := below(installedAt, installedFiles("1.0.0"))
			f[installedAt+"/README.md"] = "added\n"
			return f
		}},
		"a hard link":                {plant: func(w projWorld) { w.Name(w.root, preset, "store.json") }},
		"a hard link to other bytes": {plant: func(w projWorld) { w.Name(w.root, "a.json", preset) }, at: preset, says: "has the digest"},
		"a linked package folder": {files: func() map[string]string { return below(store, installedFiles("1.0.0")) },
			plant: func(w projWorld) { w.Link(w.root, installedAt, "../.store/rulebook@1.0.0") }},
		"a linked file": {files: func() map[string]string {
			f := below(installedAt, installedFiles("1.0.0"))
			delete(f, preset)
			f["store.json"] = installedFiles("1.0.0")["presets/lint-a/a.json"]
			return f
		}, plant: func(w projWorld) { w.Link(w.root, preset, "../../../../../store.json") }},
		"a linked file of other bytes": {files: func() map[string]string {
			f := below(installedAt, installedFiles("1.0.0"))
			delete(f, preset)
			return f
		}, plant: func(w projWorld) { w.Link(w.root, preset, "../../../../../a.json") }, at: preset, says: "has the digest"},
		"a file led out": {files: func() map[string]string {
			f := below(installedAt, installedFiles("1.0.0"))
			delete(f, preset)
			return f
		}, plant: func(w projWorld) { w.Link(w.root, preset, "../../../../../../elsewhere.json") }, at: preset, says: "leads out of the project"},
		"a package folder led out": {files: func() map[string]string { return nil },
			plant: func(w projWorld) { w.Link(w.root, installedAt, "../../../elsewhere") }, at: installedAt, says: "leads out of the project"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := below(installedAt, installedFiles("1.0.0"))
			if c.files != nil {
				files = c.files()
			}
			w, l, a := installedWorld(t, true, files)
			if c.plant != nil {
				c.plant(w)
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if f := ofKind(got, model.GateNoBuildInstalled); len(f) != 0 {
				t.Errorf("findings = %+v, want none that no build is installed", f)
			}
			f := ofKind(got, model.GateInstalledFileDiffers)
			if c.at == "" {
				if len(f) != 0 {
					t.Errorf("findings = %+v, want none", f)
				}
				return
			}
			if len(f) != 1 || f[0].File != c.at || !strings.Contains(f[0].Msg, c.says) {
				t.Fatalf("findings = %+v, want one at %s saying %q", f, c.at, c.says)
			}
			if !failsOn(got, []model.GateKind{model.GateInstalledFileDiffers}) || failsOn(got, []model.GateKind{model.GateUpgradeOwed}) {
				t.Errorf("the finding must fail the check, and be of no other kind")
			}
		})
	}
}

// TestCheckNamesTheRuleOfAChangedInstalledAndPlacedFile: an edited installed
// file is under the rule bound to installed, and a placed file that is gone
// under the one bound to placed. The rule's name takes nothing from the
// finding: it is red where the binding is off or lowered, and where the rule
// is waived. No row says either rule was not checked.
//
// Planted: ruleByDigest left out of the check, one key for both, a finding
// dropped for a binding that is off or a waiver, or the two keys left among
// unjudgedKeys'.
func TestCheckNamesTheRuleOfAChangedInstalledAndPlacedFile(t *testing.T) {
	t.Parallel()
	const preset = installedAt + "/presets/lint-a/a.json"
	const placed = ".gragas/presets/lint-a/b.json"
	for name, c := range map[string]struct {
		severity string
		waived   bool
	}{
		"as written": {severity: "error"},
		"off":        {severity: "off"},
		"lowered":    {severity: "warn"},
		"waived":     {severity: "error", waived: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := below(installedAt, installedFiles("1.0.0"))
			files[preset] = "{\"k\":\"off\"}\n"
			w, l, a := installedWorld(t, true, files)
			book := releaseBook(testedIdentity("0.1.0"), "k")
			bound := func(id, key string) model.Rule {
				return changed(rule(id, "active", "gragas", key), func(r *model.Rule) {
					r.Bindings[0].Severity = model.Severity(c.severity)
					// an entry that is off says why
					if c.severity == "off" {
						r.Bindings[0].Reason = "the project's own build"
					}
				})
			}
			maps.Copy(book, projBook(goRules(rule("go.errors.1", "active", "lint-a", "k"),
				bound("go.errors.2", "installed"), bound("go.errors.3", "placed"))))
			book["presets/lint-a/b.json"] = "{}\n"
			installedRelease(t, w, &l, &a, book)
			l.Records.Lock.Tools = []model.LockFile{{Path: placed, Digest: digest.Prefixed([]byte("{}\n"))}}
			if c.waived {
				for _, id := range []string{"go.errors.2", "go.errors.3"} {
					l.Pin.Skips = append(l.Pin.Skips, model.Skip{Rule: id})
				}
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			rules := map[string]model.RuleID{}
			for _, f := range ofKind(got, model.GateInstalledFileDiffers) {
				rules[f.File] = f.Rule
			}
			if want := map[string]model.RuleID{preset: "go.errors.2", placed: "go.errors.3"}; !maps.Equal(rules, want) {
				t.Errorf("rules by file = %v, want %v; findings = %+v", rules, want, got.Findings)
			}
			if !failsOn(got, []model.GateKind{model.GateInstalledFileDiffers}) {
				t.Errorf("the finding must fail the check")
			}
			for _, row := range got.NotChecked {
				if strings.Contains(row.Msg, "no check below a pin judges") {
					t.Errorf("a row says a judged rule was not checked: %s", row.Msg)
				}
			}
		})
	}
}

// TestCheckSaysThatNoBuildIsInstalled: a project with a lock and no installed
// build has one finding where a tool reads its release from that build: its
// plugin locates one and builds nothing. It names the tool and no file, is no
// reason to end not ready, and fails on neither id CI names. A tool whose plugin
// builds is held by its placed file, and one whose plugin locates none has no
// installed build to miss: neither has the finding nor a row of its own. A
// folder pin with no lock has none.
//
// Risk: a pass over a project with nothing installed reads as every installed
// file held. Planted: the finding taken out of installedChecks loses it, and one
// said for every tool that locates a build asks a project to install a package
// no run reads.
func TestCheckSaysThatNoBuildIsInstalled(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		located, builds, folder bool
		want                    int
	}{
		"not installed yet":             {located: true, want: 1},
		"a tool that builds":            {located: true, builds: true},
		"no plugin that locates one":    {},
		"a tool that builds, no locate": {builds: true},
		"a folder pin with no lock":     {located: true, folder: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, c.located, nil)
			servedAs(w, l.Root, c.located, c.builds)
			if c.folder {
				onFolder(w, &l)
				l.Records.Lock = nil
			}
			// check holds the placed file of a tool that builds, and not its package
			if c.builds {
				const at = ".gragas/presets/lint-b/lint-b.conf"
				built := releaseBook(testedIdentity("0.1.0"), "k")
				// the release ships the manifest that places the tool's file
				built["plugins/lint-b/1.0.0/plugin.json"] = strings.ReplaceAll(coreapi.TabledManifest("lint-b"), "standin.conf", "lint-b.conf")
				built["plugins/lint-b/1.0.0/"+pluginbundle.ModuleFile] = "module"
				built["presets/lint-b/lint-b.conf"] = "a on\n"
				installedRelease(t, w, &l, &a, built)
				if err := w.Ports().Writer.Replace(l.Root, at, []byte("a on\n")); err != nil {
					t.Fatal(err)
				}
				l.Records.Lock.Tools = append(l.Records.Lock.Tools, model.LockFile{Path: at, Digest: digest.Prefixed([]byte("a on\n"))})
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateNoBuildInstalled)
			if len(f) != c.want || len(ofKind(got, model.GateInstalledFileDiffers)) != 0 {
				t.Fatalf("findings = %+v, want %d that no build is installed and none of a file", got.Findings, c.want)
			}
			if c.want == 1 && (f[0].File != ".gragas/lock.json" || !strings.Contains(f[0].Msg, "no installed build of release 1.0.0 was found for lint-b")) {
				t.Errorf("finding = %+v, want it at the lock, naming its release and the tool", f[0])
			}
			if c.want == 0 && len(notCheckedWith(got, "installed build")) != 0 {
				t.Errorf("rows = %+v, want none that names an installed build", got.NotChecked)
			}
			if failsOn(got, []model.GateKind{model.GateInstalledFileDiffers, model.GateUpgradeOwed}) || got.Word() == model.NotReady {
				t.Errorf("a project with no build installed fails on the ids CI names, or is not ready")
			}
		})
	}
}

// servedAs installs b-lint's plugin of lint-b, which locates the release's
// package where located, and builds only where builds.
func servedAs(w projWorld, root model.Root, located, builds bool) {
	pl := servedBy(w.World, root, "b-lint", "1.0.0", "lint-b")
	if located {
		from := "node_modules"
		pl.Facts.ResolveFrom = &from
		pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	}
	if builds {
		// the file its release places, so that check holds it
		pl.Facts.Build.Names = []string{"lint-b.conf"}
		pl.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
			return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "lint-b.conf", Role: plugin.RoleBuilt, Text: "a on\n"}}}, nil
		}
	}
	if !builds {
		pl.Facts.Build = nil
		pl.Facts.Provides = slices.DeleteFunc(pl.Facts.Provides, func(op plugin.Op) bool { return op == plugin.OpBuild })
	}
}

// TestPluginsThatCannotBeOpenedLeaveTheInstalledBuildNotChecked: where the
// plugins cannot be opened, no place of a build is known, and a row says that
// the build was not held to the lock: not that none is installed.
//
// Risk: a plugin that does not open hides the installed files with a word that
// is not true. Planted: the row left out of installedChecks loses it.
func TestPluginsThatCannotBeOpenedLeaveTheInstalledBuildNotChecked(t *testing.T) {
	t.Parallel()
	w, l, a := installedWorld(t, true, nil)
	servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-b").OpenErr = errors.New("the plugin does not open")
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if n := notCheckedWith(got, "the installed build was not held to the lock"); len(n) != 1 || n[0].Tool != "" {
		t.Errorf("rows = %+v, want one that names no tool", got.NotChecked)
	}
	if f := ofKind(got, model.GateNoBuildInstalled); len(f) != 0 {
		t.Errorf("findings = %+v, want none that no build is installed", f)
	}
	// a must rule a tool holds is not judged, which ends the check
	if f := ofKind(got, model.GateNotJudged); len(f) == 0 || !f[0].Fails() || f[0].Rule != "go.errors.1" {
		t.Errorf("findings = %+v, want the rule not judged", got.Findings)
	}
}

// TestCheckSaysThatAnInstalledBuildIsAtAnotherReleaseThanTheLock: an installed
// build whose own manifest gives another version than the lock's is one
// upgrade-owed that names both, and none of its files is held to a lock of
// another release; the finding fails the check.
// A manifest that gives no version that can be read is no such finding:
// the files are held to the lock, and the manifest is the one that differs.
//
// Risk: a dependency bumped with no upgrade run changes the rules the tools
// hold, and check passes. Planted: the compare in movedBuild taken out reports
// each changed file and no upgrade owed.
func TestCheckSaysThatAnInstalledBuildIsAtAnotherReleaseThanTheLock(t *testing.T) {
	t.Parallel()
	const manifest = installedAt + "/package.json"
	for name, c := range map[string]struct {
		installed, says, fix string // says is "" where the version is not one
	}{
		"past the lock":     {installed: "1.1.0", says: "the installed build is at 1.1.0, the lock at 1.0.0", fix: "accept the upgrade plan to release 1.1.0"},
		"behind the lock":   {installed: "0.9.0", says: "the installed build is at 0.9.0, the lock at 1.0.0", fix: "install release 1.0.0, which the lock holds"},
		"no order between":  {installed: "nightly", says: "the installed build is at nightly, the lock at 1.0.0", fix: "accept the upgrade plan to release nightly"},
		"no version at all": {installed: "1.1.0 and more"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := installedFiles("1.0.0")
			files["package.json"] = installedFiles(c.installed)["package.json"]
			if c.says != "" {
				files["presets/lint-a/a.json"] = "{\"k\":\"off\"}\n"
			}
			w, l, a := installedWorld(t, true, below(installedAt, files))
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			owed, differs := ofKind(got, model.GateUpgradeOwed), ofKind(got, model.GateInstalledFileDiffers)
			if c.says == "" {
				if len(owed) != 0 || len(differs) != 1 || differs[0].File != manifest {
					t.Fatalf("findings = %+v, want the manifest alone, as a file that differs", got.Findings)
				}
				return
			}
			if len(owed) != 1 || len(differs) != 0 || owed[0].File != manifest || !strings.Contains(owed[0].Msg, c.says) || !strings.HasPrefix(owed[0].Fix, c.fix) {
				t.Fatalf("findings = %+v, want one upgrade owed at %s saying %q, with the fix %q", got.Findings, manifest, c.says, c.fix)
			}
			if !failsOn(got, []model.GateKind{model.GateUpgradeOwed}) || failsOn(got, []model.GateKind{model.GateInstalledFileDiffers}) || got.Word() != model.Findings {
				t.Errorf("an upgrade owed must fail the check, and no installed file with it: %q", got.Word())
			}
		})
	}
}

// TestCheckHoldsEveryInstalledCopyOfAMonorepoToTheOneLock: two packages with a
// copy each are both held, so an edit to the second is found; one copy that
// two packages reach, by a link of each or placed above them, is held once; and
// a package whose copy moved on is owed the upgrade while the other's is held.
//
// Risk: a monorepo's second copy is edited and only the first is read.
// Planted: installedCopies made to stop at its first copy loses the second's
// finding; its seen test taken out gives the shared copy's twice; nearestBuild
// kept to the package's own folder says nothing of the one above.
func TestCheckHoldsEveryInstalledCopyOfAMonorepoToTheOneLock(t *testing.T) {
	t.Parallel()
	const one, two, store = "apps/one/" + installedAt, "apps/two/" + installedAt, "store/rulebook"
	edited := installedFiles("1.0.0")
	edited["presets/lint-a/a.json"] = "{\"k\":\"off\"}\n"
	join := func(parts ...map[string]string) map[string]string {
		out := map[string]string{}
		for _, p := range parts {
			maps.Copy(out, p)
		}
		return out
	}
	for name, c := range map[string]struct {
		files         map[string]string
		links         []string
		differs, owed []string
	}{
		"both clean":         {files: join(below(one, installedFiles("1.0.0")), below(two, installedFiles("1.0.0")))},
		"the second edited":  {files: join(below(one, installedFiles("1.0.0")), below(two, edited)), differs: []string{two + "/presets/lint-a/a.json"}},
		"both edited":        {files: join(below(one, edited), below(two, edited)), differs: []string{one + "/presets/lint-a/a.json", two + "/presets/lint-a/a.json"}},
		"one copy, linked":   {files: below(store, edited), links: []string{one, two}, differs: []string{one + "/presets/lint-a/a.json"}},
		"one copy, above":    {files: below("apps/"+installedAt, edited), differs: []string{"apps/" + installedAt + "/presets/lint-a/a.json"}},
		"the second moved":   {files: join(below(one, edited), below(two, installedFiles("1.1.0"))), differs: []string{one + "/presets/lint-a/a.json"}, owed: []string{two + "/package.json"}},
		"one package has it": {files: below(two, edited), differs: []string{two + "/presets/lint-a/a.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			packages := map[string]string{"apps/one/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"), "apps/two/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n")}
			w, l, a := installedWorld(t, true, join(packages, c.files))
			l.Folder = ""
			a.Files.Manifest = ".gragas/manifest.json"
			a.OpenHistory = tracked(t, w, l, packages).OpenHistory
			for _, at := range c.links {
				w.Link(w.root, at, "../../../../"+store)
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			at := func(k model.GateKind) []string {
				var out []string
				for _, f := range ofKind(got, k) {
					out = append(out, f.File)
				}
				return out
			}
			if d, o := at(model.GateInstalledFileDiffers), at(model.GateUpgradeOwed); !slices.Equal(d, c.differs) || !slices.Equal(o, c.owed) {
				t.Errorf("files that differ %v and upgrades owed %v, want %v and %v", d, o, c.differs, c.owed)
			}
			if f := ofKind(got, model.GateNoBuildInstalled); len(f) != 0 {
				t.Errorf("findings = %+v, want none that no build is installed", f)
			}
		})
	}
}

// TestACheckFailsOnAnEditedInstalledFile: a project with an edited installed
// file fails its check, and one whose files are as released does not.
// Risk: a CI step that can never fail.
func TestACheckFailsOnAnEditedInstalledFile(t *testing.T) {
	t.Parallel()
	for name, edited := range map[string]bool{"edited": true, "as released": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := below(installedAt, installedFiles("1.0.0"))
			if edited {
				files[installedAt+"/presets/lint-a/a.json"] += "edited\n"
			}
			w, l, a := installedWorld(t, true, files)
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			kinds := []model.GateKind{model.GateInstalledFileDiffers, model.GateUpgradeOwed}
			if failsOn(got, kinds) != edited {
				t.Errorf("the check fails on an installed file: %t, want %t; findings %+v", !edited, edited, got.Findings)
			}
		})
	}
}

// TestCheckSaysTheInstalledAndPlacedKeysAreNotJudgedUnderAFolderPin: under a folder
// pin nothing holds an installed or a placed file, so a rule bound to
// either key has its row, and the row ends nothing.
// Risk: a rule nobody judges, and check silent about it.
func TestCheckSaysTheInstalledAndPlacedKeysAreNotJudgedUnderAFolderPin(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"installed", "placed"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, true, below(installedAt, installedFiles("1.0.0")))
			book := releaseBook(testedIdentity("0.1.0"), "k")
			withRules(book, goRules(rule("go.errors.1", "active", "lint-a", "k"), rule("go.errors.2", "active", "gragas", key)))
			installedRelease(t, w, &l, &a, book)
			w.Seed(string(w.book), book)
			onFolder(w, &l)
			l.Records.Lock = nil
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			// the same run where no rule binds the key: the row ends nothing
			withRules(book, goRules(rule("go.errors.1", "active", "lint-a", "k")))
			w.Seed(string(w.book), book)
			without, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if endsRun(got) != endsRun(without) {
				t.Errorf("the row moves the ending: %+v, without the rule %+v", got.Findings, without.Findings)
			}
			want := "go.errors.2 binds the " + key + " key, and the project has no lock of a release"
			if !slices.ContainsFunc(got.NotChecked, func(r model.NotChecked) bool { return strings.Contains(r.Msg, want) }) {
				t.Errorf("no row says %q: %+v", want, got.NotChecked)
			}
		})
	}
}

// TestCheckOfAPinnedReleaseWithNoLockIsNotReady: a release is read at its
// lock, so a project that pins one and has no lock ends not ready before any
// check holds a file to the lock.
func TestCheckOfAPinnedReleaseWithNoLockIsNotReady(t *testing.T) {
	t.Parallel()
	w, l, a := installedWorld(t, true, below(installedAt, installedFiles("1.0.0")))
	installedRelease(t, w, &l, &a, releaseBook(testedIdentity("0.1.0"), "k"))
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatalf("with the lock: %v", err)
	}
	l.Records.Lock = nil
	if _, err := checkIn(t, w, l, a); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "no lock beside the pin") {
		t.Fatalf("with no lock: %v, want ErrNotReady naming the lock", err)
	}
}

// A must rule of a tool whose installed build is not there is not judged, and
// installing the project's packages ends that: the run is not ready. Planted
// failure: the rule counted in the last line alone, and check done.
func TestCheckIsNotReadyOverAMustRuleWithNoInstalledBuild(t *testing.T) {
	t.Parallel()
	w, l, a := installedWorld(t, true, nil)
	book := releaseBook(testedIdentity("0.1.0"), "k")
	withRules(book, goRules(rule("go.errors.1", "active", "lint-a", "k"), rule("go.errors.2", "active", "lint-b", "k")))
	installedRelease(t, w, &l, &a, book)
	pl := servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-b")
	from := "node_modules"
	pl.Facts.ResolveFrom = &from
	pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	pl.Facts.Build = nil
	pl.Facts.Provides = slices.DeleteFunc(pl.Facts.Provides, func(op plugin.Op) bool { return op == plugin.OpBuild })
	pl.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-b", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	pl.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	pl.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
	}
	w.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "2.5.0"})
	w.SeedStep("lint-b", plugin.Result{Kind: plugin.KindRun})
	a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "lint-b", Files: []string{"a.json"}, Kind: "entries"})
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	named := func(n model.NotChecked) bool {
		return n.Tool == "lint-b" && strings.HasSuffix(n.Msg, "; not judged: go.errors.2")
	}
	if got.Word() != model.NotReady || !slices.ContainsFunc(got.NotChecked, named) {
		t.Errorf("check ends %q with rows %+v, unread %v, findings %+v", got.Word(), got.NotChecked, got.Unread, got.Findings)
	}
}
