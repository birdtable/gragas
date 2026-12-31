package project_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestEachPackageDeclaresItsOwnTags: the root and each folder with a manifest
// are packages, each with the pin's tags as its manifest narrows them, and a
// dimension that refuses or warns yields a row for each package with no tag of
// it, which says which of the two. One that asks for nothing yields none.
// Planted failures: a package takes the pin's tags, not its manifest's; a
// dimension that warns yields no row, or one that refuses.
func TestEachPackageDeclaresItsOwnTags(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, monorepo())
	tree := w.Ports().Tree
	l, err := loadLocked(t, tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.Packages(tree, l, names(), []string{
		"main.go", "packages/api/.gragas/manifest.json", "packages/api/internal/a.go", "packages/web/.gragas/manifest.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []project.Package{
		{ID: 1, Path: ".", Tags: []string{"part:base", "part:go", "part:web", "kind:cli", "kind:service"}},
		{ID: 2, Path: "packages/api", Tags: []string{"part:go", "kind:cli", "kind:service"}},
		{ID: 3, Path: "packages/web", Tags: []string{"part:web", "part:base", "kind:service"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Packages = %+v\nwant %+v", got, want)
	}
	rows := project.Undeclared([]project.Dimension{
		{ID: "concern", WhenMissing: "nothing"}, {ID: "kind", WhenMissing: "warn"}, {ID: "language", WhenMissing: "refuse"},
		{ID: "layer", WhenMissing: "warn"}, {ID: "part", WhenMissing: "refuse"},
	}, got)
	missing := []model.MissingTag{
		{Package: ".", Dimension: "language"}, {Package: "packages/api", Dimension: "language"}, {Package: "packages/web", Dimension: "language"},
		{Package: ".", Dimension: "layer", Warns: true}, {Package: "packages/api", Dimension: "layer", Warns: true}, {Package: "packages/web", Dimension: "layer", Warns: true},
	}
	if !reflect.DeepEqual(rows, missing) {
		t.Errorf("Undeclared = %+v, want %+v", rows, missing)
	}
}

// TestEveryPackageLacksADimensionOrNoneDoes: whatever a pin and a package's
// manifest name, a dimension with no tag in one package has none in any, since
// a manifest names a part and narrows the pin's tags, and one that names no
// kind takes the pin's. A manifest that names more than its pin is no package.
// Risk: an answer that says "this project declares no kind" where one package
// declares one. A manifest that may say it has no kind would end this, and so
// would tags a project declares by itself; then an answer has to name the
// packages again, and those it was not asked about.
func TestEveryPackageLacksADimensionOrNoneDoes(t *testing.T) {
	t.Parallel()
	dims := []project.Dimension{{ID: "kind", WhenMissing: "warn"}, {ID: "language", WhenMissing: "refuse"}, {ID: "part", WhenMissing: "refuse"}}
	accepted, widened := 0, 0
	for _, tags := range []string{`"part:go"`, `"part:go","kind:cli"`, `"part:go","part:web","kind:cli","kind:service"`} {
		for _, names := range []string{`"parts":["go"]`, `"kinds":[],"parts":["go"]`, `"kinds":["cli"],"parts":["go"]`, `"kinds":["service","cli"],"parts":["web"]`} {
			w := porttest.NewWorld(t)
			w.Seed(repoDir, git(map[string]string{
				pinName: onePin(`"name":"fixture-base","source":"rulebook"`, tags), "rulebook/parts.yaml": "x\n",
				"a/.gragas/manifest.json": `{"format":1,` + names + "}\n",
			}))
			pkgs, err := packagesOf(t, w, "a/.gragas/manifest.json")
			if _, ok := errors.AsType[*project.Widened](err); ok {
				widened++
				continue
			}
			if err != nil || len(pkgs) != 2 {
				t.Errorf("a pin of %s and a manifest of %s: %d packages, %v, want 2", tags, names, len(pkgs), err)
				continue
			}
			accepted++
			lacking := map[string]int{}
			for _, m := range project.Undeclared(dims, pkgs) {
				lacking[m.Dimension]++
			}
			for d, n := range lacking {
				if n != len(pkgs) {
					t.Errorf("a pin of %s and a manifest of %s: %d of %d packages declare no %s, want all or none", tags, names, n, len(pkgs), d)
				}
			}
		}
	}
	if accepted != 9 || widened != 3 {
		t.Errorf("%d projects accepted and %d with a manifest wider than the pin, want 9 and 3", accepted, widened)
	}
}

// packagesOf are the packages of the project seeded in w, its manifest at file.
func packagesOf(t *testing.T, w *porttest.World, file string) ([]project.Package, error) {
	t.Helper()
	p := w.Ports()
	l, err := loadLocked(t, p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
	if err != nil {
		t.Fatal(err)
	}
	return project.Packages(p.Tree, l, names(), []string{file})
}

// TestAFolderWithAPinAloneHasTheTagsAbove: a folder with a package's pin and no
// manifest is a package of the answers with the tags of the package above it,
// and is asked for no tag of its own; what is missing is said of the one above.
// Risk: the folder has the pin's tags past a manifest that narrows them, or a
// project is asked for the kind of a folder that declares nothing.
func TestAFolderWithAPinAloneHasTheTagsAbove(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, monorepo())
	p := w.Ports()
	l, err := loadLocked(t, p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
	if err != nil {
		t.Fatal(err)
	}
	l.Packages = []project.PackagePin{{Folder: "packages/api"}, {Folder: "packages/api/internal"}, {Folder: "tools"}}
	got, err := project.Packages(p.Tree, l, names(), []string{"packages/api/.gragas/manifest.json"})
	if err != nil {
		t.Fatal(err)
	}
	all := []string{"part:base", "part:go", "part:web", "kind:cli", "kind:service"}
	api := []string{"part:go", "kind:cli", "kind:service"}
	want := []project.Package{
		{ID: 1, Path: ".", Tags: all},
		{ID: 2, Path: "packages/api", Tags: api},
		{ID: 3, Path: "packages/api/internal", Tags: api, Above: "packages/api"},
		{ID: 4, Path: "tools", Tags: all, Above: "."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Packages = %+v\nwant %+v", got, want)
	}
	missing := []model.MissingTag{{Package: ".", Dimension: "layer"}, {Package: "packages/api", Dimension: "layer"}}
	if rows := project.Undeclared([]project.Dimension{{ID: "layer", WhenMissing: "refuse"}}, got); !reflect.DeepEqual(rows, missing) {
		t.Errorf("Undeclared = %+v, want %+v", rows, missing)
	}
	folders := []string{"packages/api/internal"}
	if d := project.Declarers(got, folders); !reflect.DeepEqual(d, []string{"packages/api/internal", "packages/api"}) {
		t.Errorf("Declarers(%q) = %q", folders, d)
	}
}

// TestAPathIsHeldByTheNearestPackage: a file is held by the package it is in, a
// package's own folder by that package, and a path in none by the root's; each
// package is named once, in the packages' order.
// Risk: a query about a package's folder is judged by the package above it.
// Planted: a path looked up from the folder above it alone.
func TestAPathIsHeldByTheNearestPackage(t *testing.T) {
	t.Parallel()
	pkgs := []project.Package{{ID: 1, Path: "."}, {ID: 2, Path: "a"}, {ID: 3, Path: "a/b"}, {ID: 4, Path: "c"}}
	for name, c := range map[string]struct{ paths, want []string }{
		"no path":                    {nil, nil},
		"a file of a package":        {[]string{"a/x.go"}, []string{"a"}},
		"a file further down":        {[]string{"a/b/deep/x.go"}, []string{"a/b"}},
		"a package's folder":         {[]string{"a/b"}, []string{"a/b"}},
		"the project's folder":       {[]string{"."}, []string{"."}},
		"a name that starts as one":  {[]string{"ab/x.go"}, []string{"."}},
		"two of one, in other order": {[]string{"c/y.go", "a/x.go", "c/x.go"}, []string{"a", "c"}},
	} {
		if got := project.Holding(pkgs, c.paths); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Holding(%q) = %q, want %q", name, c.paths, got, c.want)
		}
	}
}
