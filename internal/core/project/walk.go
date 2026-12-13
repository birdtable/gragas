package project

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Walk is the paths of the files of root in scope, slash-separated and relative
// to root, in the order Tree.List gives: sorted. It is the one walk of a
// project's files; a folder is no path, and a link or a special file is a path
// as the listing gives it, left to a matcher to match or not.
func Walk(t port.Tree, root model.Root, scope model.Scope) ([]string, error) {
	entries, err := t.List(root, "", scope)
	if err != nil {
		return nil, fmt.Errorf("walk the project's files: %w", err)
	}
	paths := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.Dir {
			paths = append(paths, e.Path)
		}
	}
	return paths, nil
}
