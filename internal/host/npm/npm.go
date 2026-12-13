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
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// File is the name of the manifest Reader reads.
const File = "package.json"

// maxManifest is the most bytes a package.json is read to; a larger file is
// an error, not a read.
const maxManifest = 8 << 20

// Reader reads a package.json through Tree.
type Reader struct{ Tree port.Tree }

var _ port.Dependencies = Reader{}

// Read answers the dependencies and then the devDependencies of the
// package.json at p, each table in name order; a name in both is one row, the
// dependencies' own. A root with no package.json, and a file with neither
// table, have no rows. A file that is not JSON, is not an object, holds a
// table as anything but an object of strings, or is over the cap is an error
// that names it, and no rows.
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
	tables, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: not a package.json: %w", p, err)
	}
	var rows []model.Dependency
	seen := map[string]bool{}
	for _, table := range tables {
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

// decode answers the dependencies and then the devDependencies of a
// package.json. A map of raw messages matches keys exactly and keeps the last
// copy of a repeated key, as npm does; a struct's tags would match without
// case and merge the copies into rows npm never installs.
func decode(data []byte) ([]map[string]string, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("document: %w", err)
	}
	var tables []map[string]string
	for _, key := range []string{"dependencies", "devDependencies"} {
		var table map[string]string
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, &table); err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
		}
		tables = append(tables, table)
	}
	return tables, nil
}
