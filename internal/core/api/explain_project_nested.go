package coreapi

import (
	"context"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// nestedAt refuses a path of a nested project, as check leaves one out, with
// the line that answers it from there. A folder above the path whose pin makes
// no project, or is new since the merge base, is noted in r.noProject: the path
// is answered here. A merge base that fails to be read ends the run not ready.
func (r *projectRead) nestedAt(ctx context.Context, rel string, isDir bool) error {
	n, err := nestedSinceBase(ctx, r.p, r.l, r.ask, project.NestedAbove(r.p.Tree, r.p.FileNames, r.l, folderOfPath(r.p.Tree, r.l.Root, rel)))
	if err != nil {
		return projectNotReady(err)
	}
	if len(n.Projects) == 0 {
		// the pins of the packages that hold the path
		packaged, err := n.Packaged(r.p.Tree, r.p.FileNames, r.l)
		if err != nil {
			return projectNotReady(err)
		}
		r.l = r.l.WithPackages(packaged.Pins)
		r.noProject = answeredHere(n, loginsThen(r.names.Mask))
		return nil
	}
	folder := n.Projects[len(n.Projects)-1]
	in, err := maskNested(r.p.Owned, r.ask.NamesFile, &project.InNested{Path: rel, Folder: folder, Line: []string{"gragas", "explain", typedBelow(folder, rel, isDir)}})
	if err != nil {
		return err
	}
	return &loadNotReady{in}
}

// folderOfPath is the folder rel, a path below root, is asked about in: its own
// where it is a file.
func folderOfPath(tree port.Tree, root model.Root, rel string) string {
	if e, err := tree.Stat(root, rel); rel != "" && err == nil && !e.Dir {
		return path.Dir(rel)
	}
	return rel
}

// typedBelow is rel as it is typed in folder, the nested project it lies in.
func typedBelow(folder, rel string, isDir bool) string {
	below, ok := strings.CutPrefix(rel, folder+"/")
	if !ok {
		return "."
	}
	if isDir {
		below += "/"
	}
	// no file name is read back as a flag or a rule id
	return "./" + below
}
