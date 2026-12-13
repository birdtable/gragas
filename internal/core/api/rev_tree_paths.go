package coreapi

import (
	"errors"
	"io/fs"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// readOr is the file at p in tree, nil when it holds none.
func readOr(tree port.Tree, root model.Root, p string) ([]byte, error) {
	b, err := tree.Read(root, p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// join is dir and name as a path below the root.
func join(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// orNone is a field's value as a refusal says it.
func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

// byPath orders entries by path, byte by byte, as the tree lists them.
func byPath(a, b model.Entry) int {
	switch {
	case a.Path < b.Path:
		return -1
	case a.Path > b.Path:
		return 1
	}
	return 0
}
