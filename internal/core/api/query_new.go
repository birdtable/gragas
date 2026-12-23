package coreapi

// The paths of a query that have no file yet: a hook asks about a file before
// it is written.

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// withoutFile are those of files, paths from the project's folder, that name
// nothing on disk, each once. Nothing is read. A link that leads nowhere reads
// as nothing, and is answered by its path: the files on disk hold no link, so
// it is in the facts once. The root's view is asked, not the tree's Stat,
// which refuses a colon or a backslash whether the file is there or not. On
// Linux and macOS each is part of a name. On Windows the view refuses both, so
// such a path is not named there, and no file there can have a colon in its
// name. The view of the project's folder alone has no Stat: it would open each
// file, by a check that refuses the same names, and a link too. A view that
// cannot be opened names none, and the query says why.
func withoutFile(tree port.Tree, l project.Loaded, files []string) []string {
	view, err := tree.FS(l.Root)
	if err != nil {
		return nil
	}
	var out []string
	for _, f := range files {
		if _, err := fs.Stat(view, path.Join(l.Folder, f)); errors.Is(err, fs.ErrNotExist) && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// newNote is the one line that names absent as they were typed: typed[i] is
// what was typed for rel[i]. None where every path has its file.
func newNote(absent, rel, typed []string) []string {
	if len(absent) == 0 {
		return nil
	}
	as := make([]string, len(absent))
	for i, f := range absent {
		as[i] = typed[slices.Index(rel, f)]
	}
	return []string{"not there yet, answered by the path alone: " + strings.Join(as, ", ")}
}
