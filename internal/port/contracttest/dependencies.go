package contracttest

import (
	"errors"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// DependenciesSetup is what the Dependencies suite is run over: the port, a
// root whose manifest at Path gives exactly Want, in that order, and a root
// with no manifest at Path. Other is a file of Root that this adapter's ecosystem
// does not read. Path is the manifest of one adapter, and Want has
// a row that is Replaced if that manifest can say so. Data is the bytes of
// that manifest and Requires what they require, and Unread is bytes at Path
// that are no such manifest and hold the word Hidden.
type DependenciesSetup struct {
	D     port.Dependencies
	Root  model.Root
	Path  string
	Other string // a file of Root that exists and is no manifest of this adapter
	Want  []model.Dependency
	// Module is what the manifest at Path says it is, "" where it names none.
	Module string
	Empty  model.Root

	Data     []byte
	Requires model.DependencyManifest
	Unread   []byte
}

// Hidden is a word of DependenciesSetup.Unread, which no error may repeat.
const Hidden = "hidden-word"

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
		{"Module answers the manifest's module, and nothing for any other path", depsModule},
		{"Requires answers what the bytes require, and the list is the caller's to change", requiresOfBytes},
		{"Requires answers every name Read answers for the same manifest", requiresEachNameRead},
		{"Requires answers nothing for a path that is no manifest of its ecosystem", requiresNoManifestPath},
		{"Requires refuses a manifest it cannot read by its path and none of its text", requiresUnread},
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

func depsModule(t *testing.T, s DependenciesSetup) {
	t.Helper()
	got, err := s.D.Module(s.Root, s.Path)
	if err != nil || got != s.Module {
		t.Errorf("Module(%q) = %q, %v, want %q", s.Path, got, err, s.Module)
	}
	for what, at := range map[string]struct {
		root model.Root
		path string
	}{"no manifest of its ecosystem": {s.Root, path.Join(path.Dir(s.Path), s.Other)}, "a root with no manifest": {s.Empty, s.Path}} {
		if got, err := s.D.Module(at.root, at.path); err != nil || got != "" {
			t.Errorf("Module of %s = %q, %v, want nothing", what, got, err)
		}
	}
	// an adapter that answers a module reads for it, so it refuses as Read does
	if _, err := s.D.Module(s.Root, "../"+s.Path); s.Module != "" && !errors.Is(err, port.ErrOutside) {
		t.Errorf("Module of a path that leaves the root = %v, want ErrOutside", err)
	}
}

// sameRequires is whether two manifests say the same.
func sameRequires(a, b model.DependencyManifest) bool {
	return a.Name == b.Name && a.Ecosystem == b.Ecosystem && slices.Equal(a.Requires, b.Requires)
}

func requiresOfBytes(t *testing.T, s DependenciesSetup) {
	t.Helper()
	for range 2 {
		got, ok, err := s.D.Requires(s.Path, s.Data)
		if err != nil || !ok || !sameRequires(got, s.Requires) {
			t.Fatalf("Requires(%q) = %+v, %t, %v, want %+v", s.Path, got, ok, err, s.Requires)
		}
		for i := range got.Requires {
			got.Requires[i].Name = "changed by the caller"
		}
	}
}

func requiresEachNameRead(t *testing.T, s DependenciesSetup) {
	t.Helper()
	rows, err := s.D.Read(s.Root, s.Path)
	if err != nil || len(rows) == 0 {
		t.Fatalf("Read(%q) = %v, %v", s.Path, rows, err)
	}
	got, _, err := s.D.Requires(s.Path, s.Data)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if !slices.ContainsFunc(got.Requires, func(q model.Requirement) bool { return q.Name == r.Name }) {
			t.Errorf("Read answers %s and Requires does not: %+v", r.Name, got.Requires)
		}
	}
}

func requiresNoManifestPath(t *testing.T, s DependenciesSetup) {
	t.Helper()
	got, ok, err := s.D.Requires(path.Join(path.Dir(s.Path), s.Other), s.Data)
	if err != nil || ok || !sameRequires(got, model.DependencyManifest{}) {
		t.Fatalf("Requires of a path that is no manifest = %+v, %t, %v, want false and no error", got, ok, err)
	}
}

func requiresUnread(t *testing.T, s DependenciesSetup) {
	t.Helper()
	if !strings.Contains(string(s.Unread), Hidden) {
		t.Fatalf("the bytes that are no manifest do not hold %q", Hidden)
	}
	got, ok, err := s.D.Requires(s.Path, s.Unread)
	if err == nil || ok || !sameRequires(got, model.DependencyManifest{}) {
		t.Fatalf("Requires of bytes that are no manifest = %+v, %t, %v, want an error and nothing else", got, ok, err)
	}
	// nothing wraps it, so what it says is what its two fields hold
	refused, typed := errors.AsType[*model.ManifestNotRead](err)
	if !typed || errors.Unwrap(err) != nil {
		t.Fatalf("Requires answers %v, want a *model.ManifestNotRead with nothing around it", err)
	}
	if refused.Path != s.Path || strings.Contains(refused.Why, Hidden) {
		t.Errorf("the refusal is of %q for %q, want of %q and no word of the file", refused.Path, refused.Why, s.Path)
	}
}
