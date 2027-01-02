package coreapi

// The placed files check says of that the release places no more: one the lock
// still holds, and one in the folder that gragas reads nothing of.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// dropped adds each placed file the lock holds that the release places no more.
// What a tool is built into says which those are, so a tool whose build had no
// answer in this run has none said, and neverSeen ends the run for its files.
func (c *placedCheck) dropped() {
	now := toPlace{unused: c.from.unused, off: c.off, roots: c.from.roots}
	for _, tool := range c.from.tools() {
		now.files = append(now.files, c.built[tool]...)
	}
	gone, err := projectPlaces{l: c.l, files: now}.dropped(c.tree)
	if err != nil {
		c.unchecked("the placed files the lock holds were not all checked: " + err.Error())
		c.neverSeen(false)
		return
	}
	for _, f := range gone.Files {
		_, answered := c.built[f.Tool]
		if c.named(f.Path) || !answered && slices.Contains(c.from.tools(), f.Tool) {
			continue
		}
		msg := "the placed file " + f.Path + ": " + gone.firsts[f.Path](c.say)
		// nobody edited a file the pin's parts ask for no more: it is behind
		if c.from.unused[f.Tool] || c.off[f.Tool] {
			c.outOfDate(f.Path, msg, takeAway)
		} else {
			c.differs(f.Path, msg, placeAgain)
		}
	}
	c.neverSeen(true)
}

// beside is why the file at at is none gragas reads, "" for one the release
// places, one the lock holds and the project's own that is built in.
func (c *placedCheck) beside(at string) string {
	if path.Dir(at) == path.Join(".gragas", presetsDir) {
		return "a file of a tool is read in the folder of its tool, and this is no folder"
	}
	tool, name, _ := strings.Cut(strings.TrimPrefix(at, path.Join(".gragas", presetsDir)+"/"), "/")
	version := "release " + c.l.Pin.Version
	own, owns := c.from.owns[tool]
	placed := func(f project.PlaceFile) bool { return f.Path() == at }
	switch {
	case slices.ContainsFunc(c.from.files, placed), slices.ContainsFunc(c.built[tool], placed), c.holds(at), owns && own == name:
		return ""
	case owns:
		return "the plugin " + version + " ships for " + tool + " reads " + own + " of the project's own, and no other file"
	case slices.Contains(c.from.tools(), tool):
		return "the plugin " + version + " ships for " + tool + " reads no file of the project's own here"
	}
	if c.from.unused[tool] {
		return "no part of this project uses " + tool
	}
	return version + " places no file for " + plugin.Shown(tool)
}
