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
// dimension that refuses yields a row for each package with no tag of it.
// Planted failures: a package takes the pin's tags, not its manifest's; a
// dimension that only warns yields a row.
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
		{ID: "kind", WhenMissing: "warn"}, {ID: "language", WhenMissing: "refuse"}, {ID: "part", WhenMissing: "refuse"},
	}, got)
	refused := []model.MissingTag{
		{Package: ".", Dimension: "language"}, {Package: "packages/api", Dimension: "language"}, {Package: "packages/web", Dimension: "language"},
	}
	if !reflect.DeepEqual(rows, refused) {
		t.Errorf("Undeclared = %+v, want %+v", rows, refused)
	}
}
