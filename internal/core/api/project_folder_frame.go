package coreapi

// From which folder a tool counts the paths of a project that lies in a folder
// of its repository. gragas keeps its folders counted from the root it was
// given: the repository's for check and upgrade, the project's own for init. A
// build is asked in the folders its tool counts from, and its answer is turned
// back.

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// The two folders a tool counts from, as the readers file says them.
const (
	countsProject    = "project"
	countsRepository = "repository"
)

// toolFolders reads the readers file's folders: by tool, the folder its paths
// are counted from. A tool it does not name is not served in a folder where its
// build asks for a line.
func toolFolders(data []byte) (map[string]string, error) {
	v, err := project.ParseTable(data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return nil, fmt.Errorf("it is no mapping: %w", err)
	}
	m := doc.Sub("folders")
	if m == nil {
		return nil, nil
	}
	out := map[string]string{}
	for _, tool := range m.Keys() {
		from := m.Str(tool)
		if from != countsProject && from != countsRepository {
			return nil, errors.New("folders holds project or repository")
		}
		out[tool] = from
	}
	return out, nil
}

// frame turns the folders of one tool's build. A folder below held is counted
// without it, and one not below it gets added in front: to is the way to the
// plugin, and back the way from it.
type frame struct{ held, added string }

// frameFor is the frame of tool's build. It is the zero frame, which turns
// nothing, at the repository's root and for a tool the readers file does not
// name.
func (o ownSettings) frameFor(tool string) (frame, error) {
	from := o.folders[tool]
	if from == "" {
		return frame{}, nil
	}
	held := o.folder
	if held == "." {
		held = ""
	}
	if from == countsProject {
		return frame{held: held}, nil
	}
	above, err := o.above()
	if err != nil {
		return frame{}, err
	}
	return frame{added: above}, nil
}

// to is the folder dir, counted from gragas's root, as the tool counts it.
func (f frame) to(dir string) string {
	switch {
	case f.held != "" && dir == f.held:
		return ""
	case f.held != "":
		return strings.TrimPrefix(dir, f.held+"/")
	case f.added != "":
		return path.Join(f.added, dir)
	}
	return dir
}

// back is the folder dir, as the tool counts it, counted from gragas's root.
func (f frame) back(dir string) string {
	switch {
	case f.held != "":
		return path.Join(f.held, dir)
	case f.added != "" && dir == f.added:
		return ""
	case f.added != "":
		return strings.TrimPrefix(dir, f.added+"/")
	}
	return dir
}

func turned(dirs []string, turn func(string) string) []string {
	out := slices.Clone(dirs)
	for i, d := range out {
		out[i] = turn(d)
	}
	return out
}

// ask is req with every folder as the tool counts it. req's own lists are left
// as they are.
func (f frame) ask(req plugin.BuildRequest) plugin.BuildRequest {
	if f == (frame{}) {
		return req
	}
	req.Packages = slices.Clone(req.Packages)
	for i := range req.Packages {
		req.Packages[i].Folder = f.to(req.Packages[i].Folder)
	}
	req.LeftOut = slices.Clone(req.LeftOut)
	for i := range req.LeftOut {
		req.LeftOut[i].Folders = turned(req.LeftOut[i].Folders, f.to)
	}
	req.Level = slices.Clone(req.Level)
	for i := range req.Level {
		req.Level[i].Folders = turned(req.Level[i].Folders, f.to)
	}
	req.Changed = slices.Clone(req.Changed)
	for i := range req.Changed {
		req.Changed[i].Folders = turned(req.Changed[i].Folders, f.to)
	}
	req.Shown = slices.Clone(req.Shown)
	for i := range req.Shown {
		req.Shown[i].Folders = turned(req.Shown[i].Folders, f.to)
	}
	return req
}

// answer is got with every folder counted from gragas's root again. A line's
// file is counted from the project's folder, but that of a package's own line
// from the folder the package's is counted from (lineFile).
func (f frame) answer(got plugin.BuildResponse) plugin.BuildResponse {
	if f == (frame{}) {
		return got
	}
	got.NotDone = slices.Clone(got.NotDone)
	for i := range got.NotDone {
		got.NotDone[i].Folders = turned(got.NotDone[i].Folders, f.back)
	}
	got.Lines = slices.Clone(got.Lines)
	for i, l := range got.Lines {
		if l.Folder != "" {
			got.Lines[i].File = f.back(l.File)
		}
		got.Lines[i].Folder = f.back(l.Folder)
	}
	return got
}
