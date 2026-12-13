package contracttest

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// DependenciesSetup is what the Dependencies suite is run over: the port, a
// root whose manifests give exactly Want, in that order, and a root with no
// manifest the port reads.
type DependenciesSetup struct {
	D     port.Dependencies
	Root  model.Root
	Want  []model.Dependency
	Empty model.Root
}

// Dependencies runs the suite of the Dependencies port: Read answers the rows
// of a root's manifests in the order they are given, each with a name and an
// ecosystem; answers them again as they were; hands the caller a list it may
// change; and answers no rows and no error for a root with no manifest.
func Dependencies(t *testing.T, build func(*testing.T) DependenciesSetup) {
	t.Helper()
	t.Run("Read answers the rows of the manifests in order, each with a name and an ecosystem", func(t *testing.T) {
		s := build(t)
		got, err := s.D.Read(s.Root)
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
	})
	t.Run("Read answers the same rows each time, and the list is the caller's to change", func(t *testing.T) {
		s := build(t)
		first, err := s.D.Read(s.Root)
		if err != nil || len(first) == 0 {
			t.Fatalf("Read(%q) = %v, %v", s.Root, first, err)
		}
		first[0].Name = "changed by the caller"
		again, err := s.D.Read(s.Root)
		if err != nil || !slices.Equal(again, s.Want) {
			t.Fatalf("Read(%q) after a change of the list = %v, %v, want %v", s.Root, again, err, s.Want)
		}
	})
	t.Run("a root with no manifest has no rows and no error", func(t *testing.T) {
		s := build(t)
		got, err := s.D.Read(s.Empty)
		if err != nil || got != nil {
			t.Fatalf("Read(%q) = %v, %v, want nil and no error", s.Empty, got, err)
		}
	})
}
