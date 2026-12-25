package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// packageTree is a Tree whose answers for the package's folder alone a test
// changes.
type packageTree struct {
	port.Tree
	pkg  model.Root
	more []model.Entry         // rows its list gets
	read func(at string) error // a read of it that fails
}

func (p packageTree) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	entries, err := p.Tree.List(root, dir, scope)
	if err == nil && root == p.pkg {
		entries = append(entries, p.more...)
	}
	return entries, err
}

func (p packageTree) ReadWithin(root model.Root, at string, most int64, names port.Names) ([]byte, error) {
	if p.read != nil && root == p.pkg {
		if err := p.read(at); err != nil {
			return nil, err
		}
	}
	return p.Tree.ReadWithin(root, at, most, names)
}

// checked is check of e with the package's folder answered as over says.
func (e *packageProject) checked(t *testing.T, over packageTree) (model.ProjectCheck, error) {
	t.Helper()
	p := e.Ports()
	over.Tree, over.pkg = p.Tree, e.root+"/"+packageIn
	p.Tree = over
	return coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, e.ask)
}

// ofPackage is what got finds of the installed package, of either kind.
func ofPackage(got model.ProjectCheck) []model.GateFinding {
	return append(ofKind(got, model.GatePackageNotTaken), ofKind(got, model.GatePackageNotThere)...)
}

// TestCheckSaysWhyThePackageIsNotTaken: with a good copy of the release in the
// releases cache, fetched or filled, check still holds the installed package to
// it. One that differs in any way, or cannot be read whole, fails the check.
// One that is not there is said and fails nothing. The words are fixed: no file
// of the package is named.
//
// Risk: the project's tools read a package that someone changed, and the check
// is green since gragas read its own copy. Planted: packageChecks answering
// nothing where the cache holds a copy.
func TestCheckSaysWhyThePackageIsNotTaken(t *testing.T) {
	t.Parallel()
	const other = "its files are not those of the release"
	for _, c := range []struct {
		name    string
		absent  bool
		changed map[string]string
		gone    string
		over    packageTree
		kind    model.GateKind // "" for no finding
		says    string
	}{
		{name: "the release"},
		{name: "node_modules and .git at its root", changed: map[string]string{"node_modules/dep/index.js": "1\n", ".git/config": "x\n"}},
		{name: "one file changed", changed: map[string]string{"sources.yaml": "zorbquux: 1\n"}, kind: model.GatePackageNotTaken, says: other},
		{name: "a file added", changed: map[string]string{"zorbquux.js": "1\n"}, kind: model.GatePackageNotTaken, says: other},
		{name: "a file added below a folder's .git", changed: map[string]string{"zorbquux/.git/config": "x\n"}, kind: model.GatePackageNotTaken, says: other},
		{name: "a file gone", gone: "sources.yaml", kind: model.GatePackageNotTaken, says: other},
		{name: "a link", over: packageTree{more: []model.Entry{{Path: "zorbquux", Link: true}}}, kind: model.GatePackageNotTaken, says: "it holds what no release holds"},
		{name: "a pipe or a device", over: packageTree{more: []model.Entry{{Path: "zorbquux", Special: true}}}, kind: model.GatePackageNotTaken, says: "it holds what no release holds"},
		{name: "a file that cannot be read", over: packageTree{read: func(string) error { return errors.New("zorbquux failed") }}, kind: model.GatePackageNotTaken, says: "it could not be read whole"},
		{name: "nothing there", absent: true, kind: model.GatePackageNotThere, says: "nothing is there"},
	} {
		for _, filled := range []bool{false, true} {
			name := c.name + "/a fetched copy"
			if filled {
				name = c.name + "/a filled copy"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				e := packageProjectOf(t)
				if filled {
					e.fillCopy(t)
				} else {
					e.fetchCopy(t)
				}
				if c.gone != "" {
					delete(e.book, c.gone)
				}
				if !c.absent {
					e.install(c.changed)
				}
				got, err := e.checked(t, c.over)
				if err != nil {
					t.Fatal(err)
				}
				found := ofPackage(got)
				if c.kind == "" {
					if len(found) != 0 {
						t.Errorf("found %+v, want nothing said of the package", found)
					}
					return
				}
				if len(found) != 1 || found[0].Kind != c.kind {
					t.Fatalf("found %+v, want one %s", found, c.kind)
				}
				f := found[0]
				if f.Fails() != (c.kind == model.GatePackageNotTaken) {
					t.Errorf("the finding fails the check: %v", f.Fails())
				}
				if !strings.Contains(f.Msg, packageIn) || !strings.Contains(f.Msg, c.says) {
					t.Errorf("said %q, want the place and %q", f.Msg, c.says)
				}
				if said := f.Entity + f.Msg + f.Fix; strings.Contains(said, "zorbquux") || strings.Contains(said, "sources.yaml") {
					t.Errorf("said %q, want no word of the package's own", said)
				}
			})
		}
	}
}

// TestACopyChangedAsThePackageIsHoldsNothing: the cached copy and the package
// changed in the same way agree with each other and not with the lock, and the
// check does not pass.
//
// Risk: the package is judged by a copy nobody held to the lock.
func TestACopyChangedAsThePackageIsHoldsNothing(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.alter(e.fetchCopy(t))
	e.install(map[string]string{"sources.yaml": e.book["sources.yaml"] + "# changed\n"})
	if got, err := e.checked(t, packageTree{}); !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("check = %+v, %v; want it not ready", ofPackage(got), err)
	}
}

// TestAPackageAheadOfTheLockIsSentToTheUpgrade: with the pin and the package at
// a new release and the lock at the old one, the package is not the lock's and
// fails the check, beside the upgrade that is owed, and the way out both name is
// the upgrade.
//
// Risk: a person who bumped the pin is told to install the old release again.
func TestAPackageAheadOfTheLockIsSentToTheUpgrade(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.fetchCopy(t)
	next := releaseBook(testedAt("0.1.0"), "k")
	next[format.RulebookFile] = boundBundle(t, "2.0.0", "k")
	e.SeedRelease(bookFrom, "v2.0.0", next)
	if _, err := releasedRoot(t.Context(), e.Ports().Medium, bookFrom, "v2.0.0"); err != nil {
		t.Fatal(err)
	}
	pin := strings.ReplaceAll(e.files[pinFile], e.sum, porttest.TreeSum(next))
	e.files[pinFile] = strings.ReplaceAll(pin, `"version":"1.0.0"`, `"version":"2.0.0"`)
	e.install(next)
	got, err := e.checked(t, packageTree{})
	if err != nil {
		t.Fatal(err)
	}
	found, owed := ofPackage(got), ofKind(got, model.GateUpgradeOwed)
	if len(found) != 1 || found[0].Kind != model.GatePackageNotTaken || !found[0].Fails() || len(owed) != 1 {
		t.Fatalf("found %+v and owed %+v, want one failing %s and one %s", found, owed, model.GatePackageNotTaken, model.GateUpgradeOwed)
	}
	const way = "accept the upgrade plan to release 2.0.0, or set the pin back to 1.0.0"
	for _, f := range []model.GateFinding{found[0], owed[0]} {
		if !strings.HasPrefix(f.Fix, way) {
			t.Errorf("%s says to do %q, want %q", f.Kind, f.Fix, way)
		}
	}
}

// TestNoRecordOfTheProjectLetsAChangedPackagePass: a live waiver and a baseline
// over the package's place take nothing from the finding, whichever rule they
// name.
//
// Risk: a pull request changes the package and waives the finding with it.
func TestNoRecordOfTheProjectLetsAChangedPackagePass(t *testing.T) {
	t.Parallel()
	for _, rule := range []string{"go.errors.1", string(model.GatePackageNotTaken)} {
		t.Run(rule, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.fetchCopy(t)
			row := strings.ReplaceAll(strings.TrimPrefix(waiverRow("w-1", "active", "2027-01-01", ""), "  - "), "\n    ", "\n")
			row = strings.ReplaceAll(strings.ReplaceAll(row, waiverPath, packageIn), "go.errors.1", rule)
			e.files[waiversFile] = jsonLine("format: 1\n" + row)
			e.files[baselinesFile] = baselinesOf(baselineFor("b-1", rule, "gragas", 5, "2027-01-01"))
			e.ask.Files.Waivers, e.ask.Files.Baselines = waiversFile, baselinesFile
			e.install(map[string]string{"sources.yaml": "changed: 1\n"})
			got, err := e.checked(t, packageTree{})
			if err != nil {
				// records that name no rule may be refused, and then nothing passes
				if rule == "go.errors.1" || !errors.Is(err, coreapi.ErrNotReady) {
					t.Fatal(err)
				}
				return
			}
			if found := ofKind(got, model.GatePackageNotTaken); len(found) != 1 || !found[0].Fails() {
				t.Errorf("found %+v, want the package's finding to fail the check", found)
			}
		})
	}
}

// TestNoCacheAndABadPackageIsNotReadyWithTheReason: with no copy in the cache
// and a package that is not the release, each reading command is not ready and
// says why the package was not taken, in fixed words. explain of a rule's id
// fetches the release then, and takes nothing from the package.
//
// Risk: a person is told to fetch, and never that the package was changed.
func TestNoCacheAndABadPackageIsNotReadyWithTheReason(t *testing.T) {
	t.Parallel()
	for _, command := range readingCommands() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.install(map[string]string{"zorbquux.js": "1\n"})
			got := e.run(t, command)
			if command == "explain" {
				if got.err != nil || got.source["release"] != 1 || e.filled(t) != "" {
					t.Errorf("err = %v after %d fetches with the filled copy %q, want the release fetched once and none filled", got.err, got.source["release"], e.filled(t))
				}
				return
			}
			if !errors.Is(got.err, coreapi.ErrNotReady) || e.filled(t) != "" {
				t.Fatalf("err = %v with the filled copy %q, want not ready and none", got.err, e.filled(t))
			}
			if said := got.err.Error(); !strings.Contains(said, "its files are not those of the release") || strings.Contains(said, "zorbquux") {
				t.Errorf("said %q, want the reason and no file of the package", said)
			}
		})
	}
}
