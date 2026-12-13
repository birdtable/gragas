// Package gomod is the adapter of port.Dependencies for the Go ecosystem: it
// reads the requires of a root's go.mod, indirect ones included, as go reads
// them, by golang.org/x/mod/modfile and no parser of its own. A replace or an
// exclude is not a dependency and is not read.
package gomod

import (
	"errors"
	"fmt"
	"io/fs"

	"golang.org/x/mod/modfile"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// File is the file Reader reads, from the root of the project.
const File = "go.mod"

// maxManifest is the most bytes a go.mod is read to; a larger file is an
// error, not a read.
const maxManifest = 8 << 20

// Reader reads the go.mod of a root through Tree.
type Reader struct{ Tree port.Tree }

var _ port.Dependencies = Reader{}

// Read answers one row for each require of the root's go.mod, in the file's
// order. A root with no go.mod has no rows. A file that is not a modfile, or
// is over the cap, is an error that names it, and no rows.
func (r Reader) Read(root model.Root) ([]model.Dependency, error) {
	data, err := r.Tree.ReadSoleWithin(root, File, maxManifest)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	f, err := modfile.ParseLax(File, data, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: not a go.mod: %w", File, err)
	}
	var rows []model.Dependency
	for _, req := range f.Require {
		rows = append(rows, model.Dependency{Name: req.Mod.Path, Version: req.Mod.Version, Ecosystem: model.EcosystemGo})
	}
	return rows, nil
}
