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
// nothing on disk, each once. The tree is asked and nothing is read. A link
// that leads nowhere reads as nothing, and is answered by its path: the files
// on disk hold no link, so it is in the facts once.
func withoutFile(tree port.Tree, l project.Loaded, files []string) []string {
	var out []string
	for _, f := range files {
		if _, err := tree.Stat(l.Root, path.Join(l.Folder, f)); errors.Is(err, fs.ErrNotExist) && !slices.Contains(out, f) {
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
