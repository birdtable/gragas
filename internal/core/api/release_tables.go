package coreapi

// The table files of a release folder: a rulebook kept as tables releases the
// files it is kept in, the rulebook table and the two tables of what it was
// tested on as the release writes them.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releasedTables are the table files of the release at version of the rulebook
// kept as tables in dir, under root: <table>.jsonl for each published table
// with a row.
func releasedTables(tree port.Tree, root model.Root, dir string, book model.Book, version string) ([]model.File, error) {
	w := writtenBook{format.Loaded{Dir: dir, Book: book}, true}
	written, err := w.releaseTargets(tree, root, version, book.Identity.Tested)
	if err != nil {
		return nil, fmt.Errorf("write the release's version into the tables: %w", err)
	}
	fresh := map[string][]byte{}
	for _, t := range written {
		fresh[t.Path] = t.Data
	}
	var out []model.File
	for _, name := range slices.Sorted(maps.Values(contract.TableFiles())) {
		at := below(dir, name)
		data, changed := fresh[at]
		if !changed {
			data, err = tree.Read(root, at)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("read %s: %w", at, err)
			}
		}
		if len(data) > 0 {
			out = append(out, model.File{Path: name, Data: data})
		}
	}
	return out, nil
}
