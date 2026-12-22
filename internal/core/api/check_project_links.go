package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// walkedLinksRow says that the links were found by a walk of the work tree,
// not from git's index, with no reason, as walkedRow does.
const walkedLinksRow = "links: git's index could not be read, so the links were found by a walk of the work tree, which counts a link git does not track"

// linkedFolderRows are a not-checked row for each link below the pin's folder
// that leads to a folder, or out of the project: no check goes through a link,
// though a build may. The links are those git tracks. With no git, or a history
// that will not open or read, they are those a walk of the work tree meets,
// which skips .git and node_modules, and a row says so (walkedLinksRow).
func linkedFolderRows(ctx context.Context, tree port.Tree, repo fs.FS, l project.Loaded, open func() (port.History, error)) []model.NotChecked {
	var out []model.NotChecked
	row := func(msg string) { out = append(out, model.NotChecked{Msg: "links: " + msg}) }
	links, tracked := trackedLinks(ctx, l, open)
	if !tracked {
		links = walkedLinks(repo, l, row)
	}
	named := len(out)
	for _, p := range links {
		// OpenIn follows a link that stays inside, and refuses a file
		switch _, err := tree.OpenIn(l.Root, p); {
		case err == nil:
			row(p + " is a link to a folder, so nothing is checked by a path through it")
		case errors.Is(err, port.ErrOutside):
			row(p + " is a link that leads out of the project, so nothing behind it is checked")
		}
	}
	if !tracked && len(out) > named {
		out = append(out, model.NotChecked{Msg: walkedLinksRow})
	}
	return out
}

// trackedLinks are the links below the pin's folder that git's index holds, and
// whether the history could be opened and read.
func trackedLinks(ctx context.Context, l project.Loaded, open func() (port.History, error)) ([]string, bool) {
	if open == nil {
		return nil, false
	}
	h, err := open()
	if err != nil {
		return nil, false
	}
	entries, err := h.Files(ctx, l.Root, "")
	if err != nil {
		return nil, false
	}
	var out []string
	for _, e := range entries {
		if e.Link && (l.Folder == "" || strings.HasPrefix(e.Path, l.Folder+"/")) {
			out = append(out, e.Path)
		}
	}
	return out, true
}

// walkedLinks are the links below the pin's folder that a walk of the work tree
// meets. A folder it cannot list is a row.
func walkedLinks(repo fs.FS, l project.Loaded, row func(string)) []string {
	start := l.Folder
	if start == "" {
		start = "."
	}
	var out []string
	err := fs.WalkDir(repo, start, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			row(p + " could not be listed, so no link below it was looked for")
			return fs.SkipDir
		case d.IsDir():
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return fs.SkipDir
			}
		case !d.Type().IsRegular():
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		row("they could not all be looked for")
	}
	return out
}
