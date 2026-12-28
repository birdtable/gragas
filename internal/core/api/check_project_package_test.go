package coreapi_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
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

// TestCheckSaysWhyThePackageIsNotTaken: with a good fetched copy of the release
// in the releases cache, alone or beside a filled one, check still holds the
// installed package to it. One that differs in any way, or cannot be read whole, fails the check.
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
				name = c.name + "/a fetched copy and a filled one"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				e := packageProjectOf(t)
				e.fetchCopy(t)
				if filled {
					e.fillCopy(t)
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

// TestStatusSaysOfThePackageWhatCheckSays: with a good fetched copy in the
// releases cache, status says nothing of the package as it was released. Of one
// with one byte changed, of a place with nothing there, and of a package past
// the lock with the pin, it warns once, in the words of check's finding and its
// way out, names no file of the package, and still answers. A listed name in the
// place is hidden.
//
// Risk: a person asks where the project stands and is not told that its tools
// read a changed package. Planted: statusRead without packageWarnings.
func TestStatusSaysOfThePackageWhatCheckSays(t *testing.T) {
	t.Parallel()
	const marked = "zorbquux"
	for name, c := range map[string]struct {
		set  func(t *testing.T, e *packageProject)
		says string // "" for no warning
	}{
		"the release": {set: func(_ *testing.T, e *packageProject) { e.install(nil) }},
		"one byte changed": {says: "its files are not those of the release", set: func(_ *testing.T, e *packageProject) {
			was := e.book["sources.yaml"]
			e.install(map[string]string{"sources.yaml": was[:len(was)-1] + " "})
		}},
		"nothing there": {says: "nothing is there", set: func(*testing.T, *packageProject) {}},
		"ahead of the lock with the pin": {says: "accept the upgrade plan to release 2.0.0", set: func(t *testing.T, e *packageProject) {
			t.Helper()
			e.install(e.bump(t))
		}},
		"a listed name in its place": {says: format.MaskedName, set: func(_ *testing.T, e *packageProject) {
			e.files[project.LockPath] = strings.ReplaceAll(e.files[project.LockPath], packageIn, packageIn+"/"+marked)
			e.SeedOutside("/names", marked+"\n")
			e.ask.NamesFile = "/names"
			e.install(map[string]string{marked + "/a.md": "one\n"})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.fetchCopy(t)
			c.set(t, e)
			checked, status := e.run(t, "check"), e.run(t, "status")
			if checked.err != nil || status.err != nil {
				t.Fatalf("check ended with %v and status with %v, want an answer of each", checked.err, status.err)
			}
			var want, got []string
			for _, f := range ofPackage(checked.check) {
				want = append(want, f.Msg+"; "+f.Fix)
			}
			for _, w := range status.status.Warnings {
				if w.Kind == model.WarnPackage {
					got = append(got, w.Msg)
				}
			}
			if !slices.Equal(got, want) || (len(got) == 1) != (c.says != "") {
				t.Fatalf("status warns %q, want check's %q", got, want)
			}
			if said := strings.Join(got, ""); !strings.Contains(said, c.says) || strings.Contains(said, "sources.yaml") || strings.Contains(said, marked) {
				t.Errorf("status warns %q, want %q, no file of the package and no listed name", said, c.says)
			}
		})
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

// bump moves the pin to release 2.0.0, which the releases cache holds, past the
// lock, and answers that release's files.
func (e *packageProject) bump(t *testing.T) map[string]string {
	t.Helper()
	next := releaseBook(testedAt("0.1.0"), "k")
	next[format.RulebookFile] = boundBundle(t, "2.0.0", "k")
	e.SeedRelease(bookFrom, "v2.0.0", next)
	if _, err := releasedRoot(t.Context(), e.Ports().Medium, bookFrom, "v2.0.0"); err != nil {
		t.Fatal(err)
	}
	pin := strings.ReplaceAll(e.files[pinFile], e.sum, porttest.TreeSum(next))
	e.files[pinFile] = strings.ReplaceAll(pin, `"version":"1.0.0"`, `"version":"2.0.0"`)
	return next
}

// TestABumpedPinShowsTheLocksReleaseAndNamesNoFetch: with the pin past the lock,
// its release fetched and the lock's filled alone, explain and query answer from
// the lock's, and say that the source was not asked for it. They name no fetch.
//
// Risk: a person is told to fetch, which asks the source for the pin's release
// and never for the one shown.
func TestABumpedPinShowsTheLocksReleaseAndNamesNoFetch(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.bump(t)
	e.install(nil)
	filled := e.fillCopy(t)
	for _, command := range []string{"explain", "query"} {
		got := e.run(t, command)
		if got.err != nil || !got.bookRead(filled) {
			t.Fatalf("%s: err = %v, want an answer from the filled copy", command, got.err)
		}
		if said := strings.Join(got.said, "\n"); !strings.Contains(said, "the source: not asked") || strings.Contains(said, "fetch") {
			t.Errorf("%s says %q, want that the source was not asked, and no fetch", command, said)
		}
	}
}

// TestABumpedPinWithABadPackageSaysWhy: with the pin past the lock, no copy of
// the lock's release in the cache and a changed package, query and check are not
// ready. query, which looked at the package, says why it was not taken. Neither
// says to fetch, which brings the pin's release and not the lock's.
//
// Risk: a changed package is never named, since the pin was bumped as well.
func TestABumpedPinWithABadPackageSaysWhy(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.bump(t)
	e.install(map[string]string{"zorbquux.js": "1\n"})
	for _, command := range []string{"query", "check"} {
		err := e.run(t, command).err
		if !errors.Is(err, coreapi.ErrNotReady) || e.filled(t) != "" {
			t.Fatalf("%s: err = %v with the filled copy %q, want not ready and none", command, err, e.filled(t))
		}
		said := err.Error()
		if want := "release 1.0.0 of example, which the lock names, is not in the releases cache"; !strings.Contains(said, want) {
			t.Errorf("%s said %q, want %q", command, said, want)
		}
		if why := "its files are not those of the release"; strings.Contains(said, why) != looksFurther(command) {
			t.Errorf("%s said %q, want %q of query alone", command, said, why)
		}
		if strings.Contains(said, "zorbquux") || strings.Contains(said, project.FetchLine) {
			t.Errorf("%s said %q, want no file of the package and no fetch", command, said)
		}
	}
}

// TestThePackagesFindingHidesAListedName: a word of the names list, far back in
// a long place the lock names, is in no sentence of the finding, whole or in
// part. A word listed by its text is taken out alone, and the rest of the place
// is said in full: a place cut to a length before the mask could end in a half
// of the word, which no list knows.
//
// Risk: a pull request writes a private name into the lock, and a public CI log
// prints it.
func TestThePackagesFindingHidesAListedName(t *testing.T) {
	t.Parallel()
	const marked = "zorbquux"
	deep := strings.Repeat("deep/", 60)
	for list, line := range map[string]string{"by its hash": digest.Hex([]byte(marked)), "by its text": marked} {
		t.Run(list, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.fetchCopy(t)
			e.files[project.LockPath] = strings.ReplaceAll(e.files[project.LockPath], packageIn, packageIn+"/"+deep+marked+"/end")
			e.SeedOutside("/names", line+"\n")
			e.ask.NamesFile = "/names"
			e.install(map[string]string{deep + marked + "/end/a.md": "one\n"})
			got, err := e.checked(t, packageTree{})
			if err != nil {
				t.Fatal(err)
			}
			found := ofKind(got, model.GatePackageNotTaken)
			if len(found) != 1 {
				t.Fatalf("found %+v, want one %s", ofPackage(got), model.GatePackageNotTaken)
			}
			f := found[0]
			if strings.Contains(f.Entity+f.Msg+f.Fix, marked[:4]) || !strings.Contains(f.Msg, format.MaskedName) {
				t.Errorf("said %q, %q and %q, want the listed name hidden", f.Entity, f.Msg, f.Fix)
			}
			if said := packageIn + "/" + deep + format.MaskedName + "/end"; line == marked && f.Entity != "package "+said {
				t.Errorf("said %q, want the place in full but for the name: %q", f.Entity, said)
			}
		})
	}
}

// TestAnIgnoreLineInAChangedPackageHidesNothing: a file added to the package
// carries an ignore comment that a live waiver over that file clears, and the
// package's finding still fails the check. With no waiver the comment is a
// finding of its own, which shows that the comment is read.
//
// Risk: a pull request changes the package and brings the comment and the
// waiver that let it through.
func TestAnIgnoreLineInAChangedPackageHidesNothing(t *testing.T) {
	t.Parallel()
	for _, waived := range []bool{true, false} {
		t.Run(fmt.Sprintf("waived %v", waived), func(t *testing.T) {
			t.Parallel()
			const added = "added.go"
			e := packageProjectOf(t)
			e.fetchCopy(t)
			e.ask.Readers.Rows[0].Exclusions, e.ask.Readers.Rows[0].Directive = linterCounting()[0].Exclusions, "nolint"
			e.ask.Files.Waivers = waiversFile
			if waived {
				row := strings.ReplaceAll(strings.TrimPrefix(waiverRow("w-1", "active", "2027-01-01", ""), "  - "), "\n    ", "\n")
				e.files[waiversFile] = jsonLine("format: 1\n" + strings.ReplaceAll(row, waiverPath, packageIn+"/"+added))
			}
			comment := "package a\n\nvar A = 1 //nolint:k // w-1\n"
			e.install(map[string]string{added: comment})
			index := maps.Clone(e.files)
			index[packageIn+"/"+added] = comment
			e.SeedRepo(e.root, porttest.Repo{Index: index,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{"a.json": "{}\n"}}}})
			e.ask.OpenHistory = func() (port.History, error) { return e.Ports().History, nil }
			e.ask.BaseRef = "origin/main"
			got, err := e.checked(t, packageTree{})
			if err != nil {
				t.Fatal(err)
			}
			if found := ofKind(got, model.GatePackageNotTaken); len(found) != 1 || !found[0].Fails() {
				t.Errorf("found %+v, want the package's finding to fail the check", found)
			}
			if lines := ofKind(got, model.GateWaiverSuppression); (len(lines) == 0) != waived {
				t.Errorf("the comment's findings are %+v, want none only where it is waived", lines)
			}
		})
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
	e.install(e.bump(t))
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
				t.Fatal(err)
			}
			if found := ofKind(got, model.GatePackageNotTaken); len(found) != 1 || !found[0].Fails() {
				t.Errorf("found %+v, want the package's finding to fail the check", found)
			}
		})
	}
}

// TestNoCacheAndABadPackageIsNotReadyWithTheReason: with no copy in the cache
// and a package that is not the release, each reading command is not ready.
// query, which looked at the package, says why it was not taken, in fixed words;
// status and check open none and say to fetch. explain of a rule's id fetches the
// release then, and takes nothing from the package.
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
			said := got.err.Error()
			if strings.Contains(said, "its files are not those of the release") != looksFurther(command) || strings.Contains(said, "zorbquux") || !strings.Contains(said, project.FetchLine) {
				t.Errorf("said %q, want the fetch, the reason of query alone and no file of the package", said)
			}
		})
	}
}
