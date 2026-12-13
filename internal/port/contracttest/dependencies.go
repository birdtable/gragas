package contracttest

import (
	"errors"
	"path"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// DependenciesSetup is what the Dependencies suite is run over: the port, a
// root whose manifest at Path gives exactly Want, in that order, and a root
// with no manifest at Path. Other is a file of Root that this adapter's ecosystem
// does not read. Path is the manifest of one adapter, and Want has
// a row that is Replaced if that manifest can say so.
type DependenciesSetup struct {
	D     port.Dependencies
	Root  model.Root
	Path  string
	Other string // a file of Root that exists and is no manifest of this adapter
	Want  []model.Dependency
	Empty model.Root
}

// Dependencies runs the suite of the Dependencies port: Read answers the rows
// of a root's manifests in the order they are given, each with a name and an
// ecosystem; answers them again as they were; hands the caller a list it may
// change; and answers no rows and no error for a root with no manifest.
func Dependencies(t *testing.T, build func(*testing.T) DependenciesSetup) {
	t.Helper()
	for _, c := range []struct {
		name string
		run  func(*testing.T, DependenciesSetup)
	}{
		{"Read answers the rows of the manifests in order, each with a name and an ecosystem", depsInOrder},
		{"Read answers the same rows each time, and the list is the caller's to change", depsAreTheCallers},
		{"a path that is no manifest of its ecosystem has no rows and no error", depsNoManifestPath},
		{"a path that leaves the root matches ErrOutside", depsOutside},
		{"a root with no manifest has no rows and no error", depsEmptyRoot},
	} {
		t.Run(c.name, func(t *testing.T) { c.run(t, build(t)) })
	}
}

func depsInOrder(t *testing.T, s DependenciesSetup) {
	t.Helper()
	got, err := s.D.Read(s.Root, s.Path)
	if err != nil {
		t.Fatalf("Read(%q) = %v", s.Root, err)
	}
	if !slices.Equal(got, s.Want) {
		t.Fatalf("Read(%q) = %v, want %v", s.Root, got, s.Want)
	}
	for _, r := range got {
		if r.Name == "" || r.Ecosystem == "" {
			t.Errorf("row %+v has no name or no ecosystem", r)
		}
	}
}

func depsAreTheCallers(t *testing.T, s DependenciesSetup) {
	t.Helper()
	first, err := s.D.Read(s.Root, s.Path)
	if err != nil || len(first) == 0 {
		t.Fatalf("Read(%q) = %v, %v", s.Root, first, err)
	}
	first[0].Name = "changed by the caller"
	again, err := s.D.Read(s.Root, s.Path)
	if err != nil || !slices.Equal(again, s.Want) {
		t.Fatalf("Read(%q) after a change of the list = %v, %v, want %v", s.Root, again, err, s.Want)
	}
}

func depsNoManifestPath(t *testing.T, s DependenciesSetup) {
	t.Helper()
	got, err := s.D.Read(s.Root, path.Join(path.Dir(s.Path), s.Other))
	if err != nil || got != nil {
		t.Fatalf("Read of a path that is no manifest = %v, %v, want nil and no error", got, err)
	}
}

func depsOutside(t *testing.T, s DependenciesSetup) {
	t.Helper()
	if _, err := s.D.Read(s.Root, "../"+path.Base(s.Path)); !errors.Is(err, port.ErrOutside) {
		t.Fatalf("Read(../%s) = %v, want ErrOutside", path.Base(s.Path), err)
	}
}

func depsEmptyRoot(t *testing.T, s DependenciesSetup) {
	t.Helper()
	got, err := s.D.Read(s.Empty, s.Path)
	if err != nil || got != nil {
		t.Fatalf("Read(%q) = %v, %v, want nil and no error", s.Empty, got, err)
	}
}
