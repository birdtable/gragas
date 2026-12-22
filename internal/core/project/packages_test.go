package project_test

import (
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
	l, err := project.Load(t.Context(), tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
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
