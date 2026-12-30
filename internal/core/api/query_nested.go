package coreapi

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ownFiles parts files, paths from the project's folder, into those of this
// project and the notes that name each one of a nested project, which that
// project's pin answers for. Where every file is a nested one there is nothing
// to answer, and the refusal is explain's: the line that answers the first
// one's folder, naming the other folders. A line a word of which would change
// under the mask of names is not repeated (holdNext): the command's help is
// the line. Nor is one that typedLogin holds back.
func ownFiles(p port.Ports, l project.Loaded, q model.QueryAsk, files []string, names *format.Names) (own, notes []string, err error) {
	var first *project.InNested
	// no list given stays none, and an empty one stays a list
	own = files[:0:0]
	for _, f := range files {
		rel := path.Join(l.Folder, f)
		n := project.NestedAbove(p.Tree, p.FileNames, l, folderOfPath(p.Tree, l.Root, rel))
		if len(n.Projects) == 0 {
			own = append(own, f)
			continue
		}
		folder := n.Projects[len(n.Projects)-1]
		st, serr := p.Tree.Stat(l.Root, rel)
		inner := typedBelow(folder, rel, serr == nil && st.Dir)
		in := &project.InNested{Path: rel, Folder: folder}
		notes = append(notes, in.Error()+", the same query with --file "+inner)
		switch {
		case first == nil:
			first, in.Line = in, queryLine(q)
			first.Line = append(first.Line, "--file", inner)
		case folder == first.Folder:
			first.Line = append(first.Line, "--file", inner)
		case !slices.Contains(first.Also, folder):
			first.Also = append(first.Also, folder)
		}
	}
	if len(own) == 0 && first != nil {
		if typedLogin(q) || names != nil && slices.ContainsFunc(first.Line, func(w string) bool { return names.Mask(w) != w }) {
			first.Line = []string{"gragas", "query", "--help"}
		}
		if names != nil {
			first.Path, first.Folder = names.Mask(first.Path), names.Mask(first.Folder)
			for i, folder := range first.Also {
				first.Also[i] = names.Mask(folder)
			}
		}
		return nil, nil, &loadNotReady{first}
	}
	return own, notes, nil
}

// queryLine is the line of q without its files.
func queryLine(q model.QueryAsk) []string {
	line := []string{"gragas", "query"}
	if !q.Rules && strings.TrimSpace(q.SQL) != "" {
		line = append(line, q.SQL)
	}
	if q.All {
		line = append(line, "--all")
	}
	for _, v := range q.Params {
		line = append(line, "--param", v.Name+"="+v.Value)
	}
	return line
}

// projectFS reads the files of the project in folder below root.
func projectFS(tree port.Tree, root model.Root, folder string) (fs.FS, error) {
	repo, err := tree.FS(root)
	if err != nil || folder == "" || folder == "." {
		return repo, err
	}
	sub, err := fs.Sub(repo, folder)
	if err != nil {
		return nil, fmt.Errorf("read the project's folder %s: %w", folder, err)
	}
	return sub, nil
}
