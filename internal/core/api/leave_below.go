package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// notInGit are the records that go and that no commit holds as they are, so that
// nothing brings them back. A repository that cannot be asked holds none.
func (r *leaveRun) notInGit(ctx context.Context) []string {
	var paths []string
	for _, f := range r.out.Goes {
		if slices.Contains([]string{projectPinPath, weakerRecordPath, format.ProjectHistoryFile}, f.Path) {
			paths = append(paths, f.Path)
		}
	}
	held, err := r.inHead(ctx, paths)
	if err != nil {
		return paths
	}
	return slices.DeleteFunc(paths, func(at string) bool { return held[at] })
}

// inHead says of each of paths whether the commit the project stands on holds it
// with the bytes it has now.
func (r *leaveRun) inHead(ctx context.Context, paths []string) (map[string]bool, error) {
	history, err := historyOf(r.la.Project.OpenHistory)
	if err != nil {
		return nil, err
	}
	top, err := r.p.Tree.Locate(string(r.root), ".git")
	if err != nil {
		return nil, err
	}
	folder, err := project.FolderBelow(r.p.Tree, string(r.root))
	if err != nil {
		return nil, fmt.Errorf("find the project in its repository: %w", err)
	}
	tracked, err := history.Files(ctx, top, "HEAD")
	if err != nil {
		return nil, err
	}
	at := make([]string, len(paths))
	for i, p := range paths {
		at[i] = path.Join(folder, p)
	}
	now, err := history.WorkObjects(ctx, top, at)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for i, p := range paths {
		out[p] = now[i] != "" && slices.ContainsFunc(tracked, func(e model.Entry) bool { return e.Path == at[i] && !e.Link && e.Object == now[i] })
	}
	return out, nil
}

// below are the folders of the projects below this one, one whose pin does not
// read among them: by git's list of the files, and by a walk of the folders where
// git has none.
func (r *leaveRun) below(ctx context.Context) ([]string, error) {
	paths, listed := workPaths(ctx, r.p.Tree, r.root, r.la.Project.OpenHistory)
	if !listed {
		repo, err := r.p.Tree.FS(r.root)
		if err != nil {
			return nil, fmt.Errorf("look for projects below this folder: %w", err)
		}
		if paths, _, err = repoPaths(ctx, repo, r.root, "", nil); err != nil {
			return nil, fmt.Errorf("look for projects below this folder: %w", err)
		}
	}
	found := project.NestedOf(r.p.Tree, r.p.FileNames, project.Loaded{Root: r.root, PinPath: projectPinPath}, paths)
	out := slices.Clone(found.Projects)
	for _, f := range found.Refused {
		out = append(out, f.Path)
	}
	slices.Sort(out)
	return out, nil
}

// around is the folder of the nearest project around this one, from the
// repository's root and "" for the root itself, and whether there is one.
func (r *leaveRun) around() (string, bool) {
	top, err := r.p.Tree.Locate(string(r.root), ".git")
	if err != nil {
		return "", false
	}
	here, err := project.FolderBelow(r.p.Tree, string(r.root))
	if err != nil {
		return "", false
	}
	for here != "" && here != "." {
		here = path.Dir(here)
		if _, err := r.p.Tree.Stat(top, path.Join(here, projectLockPath)); err == nil {
			return strings.TrimPrefix(here, "."), true
		}
	}
	return "", false
}
