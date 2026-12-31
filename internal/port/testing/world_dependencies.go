package porttest

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// dependenciesPort is the fake of port.Dependencies: the rows a test seeded
// for a root.
type dependenciesPort struct{ w *World }

// depKey is a manifest of a root.
type depKey struct {
	root model.Root
	path string
}

// SeedDependencies makes rows what Dependencies.Read answers for the manifest
// at p of root, in that order. A manifest seeded with none has no rows.
// Seeding it again replaces them.
func (w *World) SeedDependencies(root model.Root, p string, rows []model.Dependency) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dependencies == nil {
		w.dependencies = map[depKey][]model.Dependency{}
	}
	w.dependencies[depKey{root, p}] = slices.Clone(rows)
}

// SeedModule makes name what Dependencies.Module answers for the manifest at
// p of root; "" takes it away.
func (w *World) SeedModule(root model.Root, p, name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.modules == nil {
		w.modules = map[depKey]string{}
	}
	w.modules[depKey{root, p}] = name
}

// Module is the module seeded, "" for a manifest never seeded with one, and
// refuses what Read refuses.
func (d dependenciesPort) Module(root model.Root, p string) (string, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if _, err := d.w.rootOf("Dependencies.Module", root); err != nil {
		return "", err
	}
	if err := inside(p); err != nil {
		return "", err
	}
	if err := d.w.depErrs[depKey{root, p}]; err != nil {
		return "", err
	}
	return d.w.modules[depKey{root, p}], nil
}

// SeedDependenciesRefused makes Dependencies.Read and Module of the manifest at p
// of root answer err and nothing, as an adapter does for a manifest it cannot read.
func (w *World) SeedDependenciesRefused(root model.Root, p string, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.depErrs == nil {
		w.depErrs = map[depKey]error{}
	}
	w.depErrs[depKey{root, p}] = err
}

// Read is the rows seeded, none for a manifest never seeded, and ErrOutside for a path that leaves the root, for the manifest at p of root, a copy the caller may change.
func (d dependenciesPort) Read(root model.Root, p string) ([]model.Dependency, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if _, err := d.w.rootOf("Dependencies.Read", root); err != nil {
		return nil, err
	}
	if err := inside(p); err != nil {
		return nil, err
	}
	if err := d.w.depErrs[depKey{root, p}]; err != nil {
		return nil, err
	}
	rows, ok := d.w.dependencies[depKey{root, p}]
	if !ok {
		return nil, nil // a manifest never seeded is not there, as a file never seeded is
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return slices.Clone(rows), nil
}

// requiresKey is a manifest by its path and its bytes.
type requiresKey struct{ path, data string }

// SeedRequires makes m what Dependencies.Requires answers for those bytes at
// p. Other bytes at a path seeded so are a manifest that cannot be read, so a
// caller that hands over the bytes of another tree is seen.
func (w *World) SeedRequires(p string, data []byte, m model.DependencyManifest) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.requires == nil {
		w.requires = map[requiresKey]model.DependencyManifest{}
	}
	m.Requires = slices.Clone(m.Requires)
	w.requires[requiresKey{p, string(data)}] = m
}

// Requires is the manifest seeded for those bytes at p, a copy the caller may
// change, and false for a path never seeded.
func (d dependenciesPort) Requires(p string, data []byte) (model.DependencyManifest, bool, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if m, ok := d.w.requires[requiresKey{p, string(data)}]; ok {
		m.Requires = slices.Clone(m.Requires)
		return m, true, nil
	}
	for k := range d.w.requires {
		if k.path == p {
			return model.DependencyManifest{}, false, &model.ManifestNotRead{Path: p, Why: "not a manifest"}
		}
	}
	return model.DependencyManifest{}, false, nil
}
