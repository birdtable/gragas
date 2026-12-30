package project_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestGatherGivesTheFilesAndTheDependenciesOfEachManifest(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{"go.mod": "x", "web/package.json": "x", "main.go": "x"})
	w.SeedDependencies(root, "go.mod", []model.Dependency{{Name: "github.com/a/b", Version: "v1.2.3", Ecosystem: model.EcosystemGo}})
	w.SeedDependencies(root, "web/package.json", []model.Dependency{{Name: "react", Version: "^18", Ecosystem: model.EcosystemNode}})
	p := w.Ports()

	got, err := project.Gather(p.Dependencies, root, "", []string{"go.mod", "main.go", "web/package.json"}, []string{"app"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"go.mod", "main.go", "web/package.json"}; !slices.Equal(got.Paths, want) {
		t.Errorf("paths = %v, want %v", got.Paths, want)
	}
	want := []project.Dependency{
		{Name: "github.com/a/b", Version: "v1.2.3", Ecosystem: "go", Manifest: "go.mod"},
		{Name: "react", Version: "^18", Ecosystem: "node", Manifest: "web/package.json"},
	}
	if !slices.Equal(got.Dependencies, want) {
		t.Errorf("dependencies = %v, want %v", got.Dependencies, want)
	}
	if !slices.Equal(got.Declared, []string{"app"}) {
		t.Errorf("declared = %v, want [app]", got.Declared)
	}
}

func TestGatherWithNoReaderHasNoDependenciesAndAManifestThatCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{"go.mod": "x"})
	p := w.Ports()

	got, err := project.Gather(nil, root, "", []string{"go.mod"}, nil)
	if err != nil || len(got.Dependencies) != 0 || len(got.Paths) != 1 {
		t.Errorf("no reader: %+v, %v; want the path and no dependencies", got, err)
	}

	bad := errors.New("go.mod is not a go.mod")
	w.SeedDependenciesRefused(root, "go.mod", bad)
	if _, err := project.Gather(p.Dependencies, root, "", []string{"go.mod"}, nil); !errors.Is(err, bad) {
		t.Errorf("a manifest that cannot be read: err = %v, want it to wrap %v", err, bad)
	}
}
