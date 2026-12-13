// Package gomod is the adapter of port.Dependencies for the Go ecosystem: it
// reads the requires of a go.mod, indirect ones included, as go reads a main
// module's, by golang.org/x/mod/modfile and no parser of its own. A row is
// Replaced when a replace line names its module.
package gomod

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// File is the name of the manifest Reader reads.
const File = "go.mod"

// maxManifest is the most bytes a go.mod is read to; a larger file is an
// error, not a read.
const maxManifest = 8 << 20

// Reader reads a go.mod through Tree.
type Reader struct{ Tree port.Tree }

var _ port.Dependencies = Reader{}

// Read answers one row for each require of the go.mod at p, in the file's
// order, as the port says. Tree.Read follows no link, and a file of more than
// one name is read: a package manager's store hard-links what it installs.
func (r Reader) Read(root model.Root, p string) ([]model.Dependency, error) {
	if path.Base(p) != File {
		return nil, nil
	}
	e, err := r.Tree.Stat(root, p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if e.Size > maxManifest {
		return nil, fmt.Errorf("%s: too large to read (%d bytes, over %d)", p, e.Size, maxManifest)
	}
	data, err := r.Tree.Read(root, p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if len(data) > maxManifest {
		return nil, fmt.Errorf("%s: too large to read (over %d bytes)", p, maxManifest)
	}
	f, err := modfile.Parse(p, data, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: not a go.mod: %w", p, err)
	}
	replaced := map[string]bool{}
	for _, rep := range f.Replace {
		replaced[rep.Old.Path] = true
	}
	var rows []model.Dependency
	for _, req := range f.Require {
		// a require a replace covers is built from where the replace points, so
		// go holds its path to no registry's form (mylib => ./mylib is a module),
		// but still to the characters an import path may hold
		check := func() error { return module.Check(req.Mod.Path, req.Mod.Version) }
		if replaced[req.Mod.Path] {
			check = func() error { return module.CheckImportPath(req.Mod.Path) }
		}
		if err := check(); err != nil {
			return nil, fmt.Errorf("%s: requires %s at %s, which go refuses: %w", p, req.Mod.Path, req.Mod.Version, err)
		}
		rows = append(rows, model.Dependency{Name: req.Mod.Path, Version: req.Mod.Version, Ecosystem: model.EcosystemGo, Replaced: replaced[req.Mod.Path]})
	}
	return rows, nil
}
