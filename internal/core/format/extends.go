package format

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ExtendsOf is the extends of the rulebook at root, read from its identity
// file alone: the parent it names with the source it is fetched from, nil for
// a rulebook that extends none. Only that file is read, so a book with
// findings elsewhere still answers; one whose identity file has a finding, or
// none, is an error, since its extends cannot be told.
func ExtendsOf(tree port.Tree, schema port.Schema, root model.Root) (*model.Extends, error) {
	dir, err := Find(tree, root)
	if err != nil {
		return nil, err
	}
	file := join(dir, IdentityFile)
	id, found, err := readFile(tree, schema, root, file, identitySchema, migrations())
	if err != nil {
		return nil, err
	}
	if id == nil || len(found) > 0 {
		return nil, fmt.Errorf("%s has a finding, so its extends cannot be read", file)
	}
	return identityOf(id).Extends, nil
}

// RecordsOf is the binding records of the rulebook at root, each file of its
// bindings/ as path, digest and bytes, read as the book reads them. A
// release's bundle holds the rules of the release alone, not the records an
// overlay keeps of a rule it borrows, so a copy's own are read from it.
func RecordsOf(tree port.Tree, root model.Root) ([]model.Opaque, error) {
	dir, err := Find(tree, root)
	if err != nil {
		return nil, err
	}
	return recordsIn(tree, root, dir)
}
