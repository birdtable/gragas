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

// shownTools reads the readers file's shown_in_folders: the tools whose paths a
// run on a hosted runner has shown counted right in a project in a folder. Each
// is one of folders.
func shownTools(data []byte, folders map[string]string) ([]string, error) {
	v, err := project.ParseTable(data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return nil, fmt.Errorf("it is no mapping: %w", err)
	}
	var shown []string
	for _, item := range doc.List("shown_in_folders") {
		tool, text := item.(string)
		if !text || folders[tool] == "" {
			return nil, errors.New("shown_in_folders holds only tools of folders")
		}
		shown = append(shown, tool)
	}
	return shown, nil
}

// frame turns the folders of one tool's build. A folder below held is counted
// without it, and one not below it gets added in front: to is the way to the
// plugin, and back the way from it.
// below is the project's folder as a tool that counts from the repository
// counts it: a package's line leads there, to the files gragas places.
type frame struct{ held, added, below string }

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
	below := path.Join(above, o.folder)
	if below == "." {
		below = ""
	}
	return frame{added: above, below: below}, nil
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

// ask is req with every folder, and for a tool that counts from the repository
// every glob, as the tool counts it, and what could not be written so. req's
// own lists are left as they are.
func (f frame) ask(req plugin.BuildRequest) (plugin.BuildRequest, []plugin.NotDone) {
	if f == (frame{}) {
		return req, nil
	}
	var not []plugin.NotDone
	req.Packages = slices.Clone(req.Packages)
	for i := range req.Packages {
		if f.below != "" {
			req.Packages[i].Entries, not = f.globs(req.Packages[i], not)
		}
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
	return req, not
}

// globs is the entries of p with each glob written from the repository's root,
// and not with a row for each rule of an entry that cannot be written so: its
// globs would mean other files, and without them it would hold everywhere.
func (f frame) globs(p plugin.BuildPackage, not []plugin.NotDone) ([]plugin.BuildEntry, []plugin.NotDone) {
	out := []plugin.BuildEntry{}
	for _, e := range p.Entries {
		all := slices.Concat(e.Files, e.Exempt)
		if !project.PlainFolder(f.below) && slices.ContainsFunc(all, func(g string) bool { return !project.FromTheRoot(g) }) {
			for _, rule := range e.Rules {
				not = append(not, plugin.NotDone{Rule: string(rule), What: "the files its globs name", Folders: []string{p.Folder},
					Why: "the name of the project's folder holds a glob character, so no glob can be written from the repository's root"})
			}
			continue
		}
		from := func(g string) string {
			if project.FromTheRoot(g) {
				return g
			}
			return f.below + "/" + g
		}
		e.Files, e.Exempt = turned(e.Files, from), turned(e.Exempt, from)
		out = append(out, e)
	}
	return out, not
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
			got.Lines[i].Target = f.leads(l)
			got.Lines[i].File = f.back(l.File)
		}
		got.Lines[i].Folder = f.back(l.Folder)
	}
	return got
}

// leads is the target of a package's line l, as the plugin answered it. A tool
// that counts from the repository climbs to a .gragas at its root, so the
// target is led to the one in the project's folder. A line of the root is
// counted from the project's folder already, and any other target stays.
func (f frame) leads(l plugin.AddLine) string {
	if f.below == "" {
		return l.Target
	}
	dir := path.Dir(lineFile(l.Folder, l.File))
	placed := path.Join(dir, l.Target)
	if !strings.HasPrefix(placed, ".gragas/") {
		return l.Target
	}
	to := climbed(dir, path.Join(f.below, placed))
	if !strings.HasPrefix(to, "../") {
		to = "./" + to
	}
	return to
}

// climbed is the way from the folder dir to at, both clean and counted from one
// root.
func climbed(dir, at string) string {
	from, to := strings.Split(dir, "/"), strings.Split(at, "/")
	if dir == "." {
		from = nil
	}
	for len(from) > 0 && len(to) > 1 && from[0] == to[0] {
		from, to = from[1:], to[1:]
	}
	return path.Join(strings.Repeat("../", len(from)), path.Join(to...))
}
