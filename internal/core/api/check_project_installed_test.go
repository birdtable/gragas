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

// installedAt is where the plugin of installedWorld says a build lies.
const installedAt = "node_modules/@example/rulebook"

// installedFiles is the release at version as a package manager installs it.
func installedFiles(version string) map[string]string {
	return map[string]string{
		"package.json":          "{\"name\":\"@example/rulebook\",\"version\":\"" + version + "\"}\n",
		coreapi.BundlePath:      "{\"release\":\"" + version + "\"}\n",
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
	w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", all)
	book := releaseBook(testedAt("0.1.0"), "k")
	book["package.json"] = installedFiles("1.0.0")["package.json"]
	w.Seed(string(w.book), book)
	pl := servedBy(w.World, l.Root, "b-lint", "1.0.0", "lint-b")
	if located {
		from := "node_modules"
		pl.Facts.ResolveFrom = &from
		pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	}
	lock := &model.LockRecord{Release: "example", Version: "1.0.0"}
	for p, data := range installedFiles("1.0.0") {
		lock.Files = append(lock.Files, model.LockFile{Path: p, Digest: digest.Prefixed([]byte(data))})
	}
	slices.SortFunc(lock.Files, func(a, b model.LockFile) int { return strings.Compare(a.Path, b.Path) })
	l.Records.Lock = lock
	return w, l, a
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
// at its path, on which a fail-on of that id fails; a hard link and a link that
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
			if !got.FailOn([]model.GateKind{model.GateInstalledFileDiffers}) || got.FailOn([]model.GateKind{model.GateUpgradeOwed}) {
				t.Errorf("a fail-on of the finding's id must fail on it, and one of another must not")
			}
		})
	}
}

// TestCheckSaysThatNoBuildIsInstalled: a project with a lock and no installed
// build, before its install or with no plugin that locates one as a Go
// project's, has one finding that says so and no file's; it is no reason to end
// not ready, and fails on neither id CI names. A project with no lock has none.
//
// Risk: a pass over a project with nothing installed reads as every installed
// file held. Planted: the finding taken out of installedChecks loses it, and
// the lock's files held at a place with nothing at it reports each as gone.
func TestCheckSaysThatNoBuildIsInstalled(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		located, noLock bool
		want            int
	}{
		"not installed yet":          {located: true, want: 1},
		"no plugin that locates one": {want: 1},
		"no lock":                    {located: true, noLock: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, c.located, nil)
			if c.noLock {
				l.Records.Lock = nil
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateNoBuildInstalled)
			if len(f) != c.want || len(ofKind(got, model.GateInstalledFileDiffers)) != 0 {
				t.Fatalf("findings = %+v, want %d that no build is installed and none of a file", got.Findings, c.want)
			}
			if c.want == 1 && (f[0].File != ".gragas/lock.json" || !strings.Contains(f[0].Msg, "no installed build of release 1.0.0")) {
				t.Errorf("finding = %+v, want it at the lock, naming its release", f[0])
			}
			if got.FailOn([]model.GateKind{model.GateInstalledFileDiffers, model.GateUpgradeOwed}) || got.Word() == model.NotReady {
				t.Errorf("a project with no build installed fails on the ids CI names, or is not ready")
			}
		})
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
}
