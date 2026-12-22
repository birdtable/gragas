package coreapi

// The speed copies of the store as cache clear reaches them: every one,
// whatever its age, since a copy holds a whole rulebook and a person who
// clears the cache counts on its being gone. Only the plain files the kind
// names are removed, and no link is followed.

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// CopiesLeft counts the files of the speed copies of k a clear would remove.
// It writes nothing.
func CopiesLeft(ports port.Ports, k CacheKind, under string) (int, error) {
	_, found, err := copiesOf(ports, k, under)
	return len(found), err
}

// CopiesSweep removes the files of the speed copies of k, under the folder
// under of the kind's folder, and answers how many.
func CopiesSweep(ports port.Ports, k CacheKind, under string) (int, error) {
	root, found, err := copiesOf(ports, k, under)
	if err != nil {
		return 0, err
	}
	for n, name := range found {
		if err := ports.Writer.Remove(root, name); err != nil {
			return n, fmt.Errorf("remove a speed copy's file: %w", err)
		}
	}
	return len(found), nil
}

// copiesOf are the plain files of k below under, and the root they are
// relative to.
func copiesOf(ports port.Ports, k CacheKind, under string) (model.Root, []string, error) {
	if k.Dir == "" {
		return "", nil, nil
	}
	root, err := ports.Tree.Open(k.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("open the cache folder: %w", err)
	}
	entries, err := ports.Tree.List(root, under, model.Every)
	if err != nil {
		return "", nil, fmt.Errorf("list the speed copies: %w", err)
	}
	var found []string
	for _, e := range entries {
		if !e.Dir && !e.Special && named(k, e.Path) {
			found = append(found, e.Path)
		}
	}
	return root, found, nil
}
