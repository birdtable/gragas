package coreapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// dirtyOutside is the paths the last commit does not hold as the work tree
// does, and that no named path holds, in path order: a tracked file whose
// bytes differ or that is gone, and a file the history does not hold at all,
// since the release reads every file of the rulebook and its commit holds
// only the named paths. A repository with no commit has none. A tracked link
// is not compared, since the port gives no object of a link in the work tree.
func dirtyOutside(ctx context.Context, p port.Ports, root model.Root, named []string) ([]string, error) {
	files, err := p.History.Files(ctx, root, "HEAD")
	if errors.Is(err, port.ErrNoRev) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if !f.Link && !f.Dir {
			paths = append(paths, f.Path)
		}
	}
	now, err := p.History.WorkObjects(ctx, root, paths)
	if err != nil {
		return nil, err
	}
	objects := map[string]string{}
	for _, f := range files {
		objects[f.Path] = f.Object
	}
	held := func(path string) bool {
		return slices.ContainsFunc(named, func(n string) bool { return path == n || strings.HasSuffix(n, "/") && strings.HasPrefix(path, n) })
	}
	var out []string
	for i, path := range paths {
		if now[i] != objects[path] && !held(path) {
			out = append(out, path)
		}
	}
	// the disk lists the repository's own folder too, which no release reads
	// or writes; the disk lists only every file, so the files the history holds are taken from it
	onDisk, err := p.Tree.List(root, "", model.Every)
	if err != nil {
		return nil, err
	}
	for _, e := range onDisk {
		if _, tracked := objects[e.Path]; !tracked && !e.Dir && !inGit(e.Path) && !held(e.Path) {
			out = append(out, e.Path)
		}
	}
	slices.Sort(out)
	return out, nil
}

// inGit is whether a path is in the repository's own folder: its first step is
// .git, by every spelling a file system opens it by. A .git folder deeper in
// the tree is never tracked and the bundle reads it, so it is not skipped.
func inGit(path string) bool {
	// red: a .git folder at any depth is skipped
	return slices.ContainsFunc(strings.Split(path, "/"), func(step string) bool { return model.SameName(step, ".git") })
}
