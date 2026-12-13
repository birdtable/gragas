// Package npm is the adapter of port.Dependencies for the npm ecosystem: it
// reads the dependencies and devDependencies of a root's package.json with
// encoding/json and no parser of its own. The version is the range as the
// file writes it.
package npm

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// File is the file Reader reads, from the root of the project.
const File = "package.json"

// maxManifest is the most bytes a package.json is read to; a larger file is
// an error, not a read.
const maxManifest = 8 << 20

// Reader reads the package.json of a root through Tree.
type Reader struct{ Tree port.Tree }

var _ port.Dependencies = Reader{}

// Read answers the dependencies and then the devDependencies of the root's
// package.json, each table in name order; a name in both is one row, the
// dependencies' own. A root with no package.json, and a file with neither
// table, have no rows. A file that is not JSON, is not an object, holds a
// table as anything but an object of strings, or is over the cap is an error
// that names it, and no rows.
func (r Reader) Read(root model.Root) ([]model.Dependency, error) {
	data, err := r.Tree.ReadSoleWithin(root, File, maxManifest)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	var doc struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: not a package.json: %w", File, err)
	}
	var rows []model.Dependency
	seen := map[string]bool{}
	for _, table := range []map[string]string{doc.Dependencies, doc.DevDependencies} {
		names := make([]string, 0, len(table))
		for name := range table {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			rows = append(rows, model.Dependency{Name: name, Version: table[name], Ecosystem: model.EcosystemNode})
		}
	}
	return rows, nil
}
