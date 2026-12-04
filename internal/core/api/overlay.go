package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// overlay is a Tree that reads the files of a plan in place of the ones on
// disk, so the plan is loaded before it is written. A file the plan does not
// name is read from the tree.
type overlay struct {
	port.Tree
	files map[string][]byte
}

func (o overlay) Read(root model.Root, path string) ([]byte, error) {
	if b, ok := o.files[path]; ok {
		return b, nil
	}
	return o.Tree.Read(root, path) //nolint:wrapcheck // the tree's own error, passed through as the port returns it
}

func (o overlay) Stat(root model.Root, path string) (model.Entry, error) {
	if b, ok := o.files[path]; ok {
		return model.Entry{Path: path, Size: int64(len(b))}, nil
	}
	return o.Tree.Stat(root, path) //nolint:wrapcheck // the tree's own error, passed through as the port returns it
}

func (o overlay) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	have, err := o.Tree.List(root, dir, scope)
	if err != nil {
		return nil, err //nolint:wrapcheck // the tree's own error, passed through as the port returns it
	}
	seen := map[string]bool{}
	for _, e := range have {
		seen[e.Path] = true
	}
	for path, b := range o.files {
		if _, in := format.Below(dir, path); in && !seen[path] {
			have = append(have, model.Entry{Path: path, Size: int64(len(b))})
		}
	}
	slices.SortFunc(have, func(a, b model.Entry) int { return compare(a.Path, b.Path) })
	return have, nil
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
