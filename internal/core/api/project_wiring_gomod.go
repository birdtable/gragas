package coreapi

import (
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// noGoModule is why tool's own command can't work from folder of repo, "" where
// nothing says so. It is a guess from two facts of the plugin: the tool is
// installed with go install, and it reads source. Such a tool is taken to need a
// go.mod in folder or above it, up to repo's root; a go.work alone does not
// serve. A field of the plugin contract that says a tool needs a Go module ends
// the guess. name is what the words call the tool.
func noGoModule(name string, m modelplugin.Tool, repo fs.FS, folder string) string {
	w := m.Wiring
	if repo == nil || w == nil || len(w.Install) < 2 || w.Install[0] != "go" || w.Install[1] != "install" || !slices.Contains(m.Targets, modelplugin.TargetSource) {
		return ""
	}
	for dir := path.Join(".", folder); ; dir = path.Dir(dir) {
		if (wired{repo: repo}).holds(path.Join(dir, "go.mod")) {
			return ""
		}
		if dir == "." {
			return "no go.mod lies in this folder or above it, and gragas takes " + name + ", a source checker installed with go install, to need one"
		}
	}
}

// wiredAt is the files the lines of the project at root are looked for in: its
// folder, and the repository above it.
func wiredAt(tree port.Tree, root model.Root) wired {
	// a folder that cannot be opened holds no file: each line then names a new one
	repo, err := tree.FS(root)
	if err != nil {
		repo = nil
	}
	files := wired{repo: repo, above: repositoryAbove(tree, root)}
	if files.above == nil {
		return files
	}
	// a folder that cannot be placed leaves the root alone to be looked at
	if below, err := project.FolderBelow(tree, string(root)); err == nil {
		files.below = below
	}
	return files
}

// noModule is noGoModule for the project's folder and the repository above it.
func (w wired) noModule(tool string, m modelplugin.Tool) string {
	why := noGoModule(tool, m, w.repo, ".")
	if why != "" && w.above != nil {
		why = noGoModule(tool, m, w.above, w.below)
	}
	return why
}
