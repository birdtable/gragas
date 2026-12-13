package project

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
)

// PackageJSONFile is the file ReadPackageJSON reads, from the project's root.
const PackageJSONFile = "package.json"

// ReadPackageJSON reads the dependencies and then the devDependencies of a
// package.json, each in name order; a name in both is one row, the
// dependencies' own. The version is the range as the file writes it. A file
// that is not JSON, is not an object, or holds either table as anything but
// an object of strings is a finding and no rows; a missing table is no rows.
// path names the file in a finding.
func ReadPackageJSON(path string, data []byte) ([]Dependency, []Finding) {
	if len(data) > maxManifest {
		return nil, []Finding{{Path: path, Msg: fmt.Sprintf("too large to read (over %d bytes)", maxManifest)}}
	}
	v, err := canon.Decode(data)
	if err != nil {
		return nil, []Finding{{Path: path, Msg: "not JSON: " + err.Error()}}
	}
	doc, ok := v.(canon.Object)
	if !ok {
		return nil, []Finding{{Path: path, Msg: "not a package.json: the document is not an object"}}
	}
	var rows []Dependency
	var finds []Finding
	seen := map[string]bool{}
	for _, table := range []string{"dependencies", "devDependencies"} {
		raw, present := doc[table]
		if !present {
			continue
		}
		obj, ok := raw.(canon.Object)
		if !ok {
			finds = append(finds, Finding{Path: path, Msg: table + " is not an object"})
			continue
		}
		for _, name := range canon.SortedKeys(obj) {
			ver, ok := obj[name].(canon.String)
			if !ok {
				finds = append(finds, Finding{Path: path, Msg: fmt.Sprintf("%s: the version of %q is not a string", table, name)})
				continue
			}
			if seen[name] {
				continue
			}
			seen[name] = true
			rows = append(rows, Dependency{Name: name, Version: string(ver), Ecosystem: EcosystemNpm})
		}
	}
	if len(finds) > 0 {
		return nil, finds
	}
	return rows, nil
}
