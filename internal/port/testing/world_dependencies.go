package porttest

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// dependenciesPort is the fake of port.Dependencies: the rows a test seeded
// for a root.
type dependenciesPort struct{ w *World }

// SeedDependencies makes rows what Dependencies.Read answers for root, in
// that order. A root seeded with none has no rows. Seeding a root again
// replaces them.
func (w *World) SeedDependencies(root model.Root, rows []model.Dependency) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dependencies == nil {
		w.dependencies = map[model.Root][]model.Dependency{}
	}
	w.dependencies[root] = slices.Clone(rows)
}

// Read is the rows seeded for root, a copy the caller may change.
func (d dependenciesPort) Read(root model.Root) ([]model.Dependency, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	rows, ok := d.w.dependencies[root]
	if !ok {
		return nil, d.w.unseeded("Dependencies.Read", "no dependencies were seeded for %s", root)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return slices.Clone(rows), nil
}
