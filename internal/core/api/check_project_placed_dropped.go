package coreapi

// The placed files check says of that the release places no more: one the lock
// still holds, and one in the folder that gragas reads nothing of.

import (
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// dropped adds each placed file the lock holds that the release places no more.
func (c *placedCheck) dropped() {
	gone, err := projectPlaces{l: c.l, files: c.from}.dropped(c.tree)
	if err != nil {
		c.unchecked("the placed files the lock holds were not all checked: " + err.Error())
		return
	}
	for _, f := range gone.Files {
		if c.named(f.Path) {
			continue
		}
		msg := "the placed file " + f.Path + ": " + gone.firsts[f.Path](c.say)
		// nobody edited a file the pin's parts ask for no more: it is behind
		if c.from.unused[f.Tool] {
			c.outOfDate(f.Path, msg, takeAway)
		} else {
			c.differs(f.Path, msg, placeAgain)
		}
	}
}

// beside is why the file at at is none gragas reads, "" for one the release
// places, one the lock holds and the project's own that is merged.
func (c *placedCheck) beside(at string) string {
	if path.Dir(at) == path.Join(".gragas", presetsDir) {
		return "a file of a tool is read in the folder of its tool, and this is no folder"
	}
	tool, name := path.Base(path.Dir(at)), path.Base(at)
	version := "release " + c.l.Pin.Version
	merge, merges := c.from.merges[tool]
	if _, packaged := c.from.packaged[tool]; packaged && merges && merge.Project == name {
		return "the rules of " + tool + " are read from the installed package, which takes no settings of the project's own: " + placeAgain
	}
	switch {
	case slices.ContainsFunc(c.from.files, func(f project.PlaceFile) bool { return f.Path() == at }), c.holds(at), merges && merge.Project == name:
		return ""
	case merges:
		return "the plugin " + version + " ships for " + tool + " merges " + merge.Project + " into " + merge.File + ", and no other file"
	case slices.Contains(c.tools(), tool):
		return "the plugin " + version + " ships for " + tool + " merges no file of a project's"
	}
	if c.from.unused[tool] {
		return "no part of this project uses " + tool
	}
	return version + " places no file for " + plugin.Shown(tool)
}
