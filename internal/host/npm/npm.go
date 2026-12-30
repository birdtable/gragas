// Package npm is the adapter of port.Dependencies for the npm ecosystem: it
// reads a package.json with encoding/json and no parser of its own. Read
// answers its dependencies and devDependencies, each version the range as the
// file writes it, and Requires the names of all four tables, its
// optionalDependencies and peerDependencies too.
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

// Module answers "": no import of a node package is filled from here.
func (Reader) Module(model.Root, string) (string, error) { return "", nil }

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
		return nil, tooLarge(p)
	}
	doc, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: not a package.json: %w", p, err)
	}
	var rows []model.Dependency
	seen := map[string]bool{}
	for _, key := range []string{"dependencies", "devDependencies"} {
		specs, err := table(doc, key)
		if err != nil {
			return nil, fmt.Errorf("%s: not a package.json: %w", p, err)
		}
		names := make([]string, 0, len(specs))
		for name := range specs {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			rows = append(rows, model.Dependency{Name: name, Version: specs[name], Ecosystem: model.EcosystemNode})
		}
	}
	return rows, nil
}

// tooLarge is the refusal of a package.json over maxManifest.
func tooLarge(p string) error {
	return fmt.Errorf("%s: %s", p, tooLargeWhy())
}

func tooLargeWhy() string { return fmt.Sprintf("too large to read (over %d bytes)", maxManifest) }

// decode is the one reading of a package.json's bytes. A map of raw messages
// matches keys exactly and keeps the last copy of a repeated key, as npm does;
// a struct's tags would match without case and merge the copies into rows npm
// never installs.
func decode(data []byte) (map[string]json.RawMessage, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("document: %w", err)
	}
	return doc, nil
}

// table is the names of one key of a package.json, each with its spec; none
// where the file lacks the key.
func table(doc map[string]json.RawMessage, key string) (map[string]string, error) {
	var out map[string]string
	if raw, ok := doc[key]; ok {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return out, nil
}
