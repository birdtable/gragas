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

// Gather is the facts of root in scope: the paths of its files (Walk), and the
// dependencies each path's manifest names, read through deps. An adapter
// answers no rows for a path that is not its manifest, so every path is asked
// and each ecosystem's reader takes its own. A nil deps is a host with no
// reader, and the project has no dependencies to match. declared is the names
// the project declares of itself.
func Gather(t port.Tree, deps port.Dependencies, root model.Root, scope model.Scope, declared []string) (Facts, error) {
	paths, err := Walk(t, root, scope)
	if err != nil {
		return Facts{}, err
	}
	f := Facts{Paths: paths, Declared: declared}
	if deps == nil {
		return f, nil
	}
	for _, p := range paths {
		rows, err := deps.Read(root, p)
		if err != nil {
			return Facts{}, fmt.Errorf("read the dependencies of %s: %w", p, err)
		}
		for _, d := range rows {
			f.Dependencies = append(f.Dependencies, Dependency{Name: d.Name, Version: d.Version, Ecosystem: string(d.Ecosystem), Manifest: p})
		}
	}
	return f, nil
}
