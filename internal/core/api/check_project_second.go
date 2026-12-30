package coreapi

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// second adds a finding for each config of tool's own that stands in the
// project's folder, where the tool is pointed at its placed file by words of the
// command that runs it: a run without the words takes the other file, so one of
// the two is judged while the other runs.
func (c *placedCheck) second(repo fs.FS, tool string) {
	s := c.from.settings[tool]
	if s == nil || s.Argv == nil {
		return
	}
	words := "the words that name its placed file"
	if i := slices.IndexFunc(s.Argv.Argv, func(w string) bool { return strings.HasPrefix(w, "-") }); i >= 0 {
		words, _, _ = strings.Cut(s.Argv.Argv[i], "=")
	}
	if len(c.from.configs[tool])+len(c.from.beside[tool]) == 0 {
		c.counted(tool, "the plugin for "+tool+" doesn't say which config "+tool+" takes by itself, so none was looked for")
		return
	}
	// what was said once: one link on the way stands for every name behind it,
	// and one file for every spelling the disk takes for it
	said := map[string]bool{}
	for _, name := range c.from.spellings(tool, c.from.configs[tool]) {
		// the one gragas placed at the root is held by the lock and checked
		// as a placed file
		if c.holds(name) {
			continue
		}
		stop, onWay := c.stands(repo, tool, name)
		// the name as the disk has it: another spelling of the placed file
		if stop == "" || said[stop] || c.holds(stop) {
			continue
		}
		said[stop] = true
		at := path.Join(c.l.Folder, stop)
		msg := tool + " takes " + plugin.Shown(at) + " when it runs without " + plugin.Shown(words)
		fix := "delete it, so that the placed file is the one config of " + tool
		if own, ok := c.from.owns[tool]; ok {
			fix = "move its lines to " + path.Join(c.l.Folder, ".gragas", presetsDir, tool, own) + " and delete it"
		}
		if onWay {
			// nothing behind the link was seen, so nothing there is to be deleted
			msg = "gragas doesn't look behind " + plugin.Shown(at) + " for a config of " + tool
			fix = "make it a folder of the project's own"
		}
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, "file "+at, at, 0, msg, fix))
	}
	// a name beside those may be a file of another main use, as package.json is
	for _, name := range c.from.spellings(tool, c.from.beside[tool]) {
		stop, onWay := c.stands(repo, tool, name)
		if stop == "" || said[stop] {
			continue
		}
		said[stop] = true
		at := plugin.Shown(path.Join(c.l.Folder, stop))
		if onWay {
			c.unjudgedTool(tool, "gragas doesn't look behind "+at+" for a config of "+tool)
			continue
		}
		c.unjudgedTool(tool, tool+" may take its config from "+at+" when it runs without "+plugin.Shown(words)+"; gragas didn't look inside")
	}
}

// stands is where below the project's folder the look for name stopped at
// something: name itself where an entry that is no folder stands there, or a
// link on the way to it, onWay, which is not followed; "" for nothing. Each
// folder's own listing is read, and stop is as the disk has it: a name in
// another letter case is seen where the disk takes it for name.
func (c *placedCheck) stands(repo fs.FS, tool, name string) (stop string, onWay bool) {
	dir, seen := path.Join(".", c.l.Folder), ""
	for rest := name; ; {
		part, below, deeper := strings.Cut(rest, "/")
		entries, err := fs.ReadDir(repo, dir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				c.unjudgedTool(tool, "a config of "+tool+" was not looked for: "+err.Error())
			}
			return "", false
		}
		i := c.entryFor(dir, entries, part)
		if i < 0 {
			return "", false
		}
		part = entries[i].Name()
		seen = path.Join(seen, part)
		switch {
		case entries[i].Type()&fs.ModeSymlink != 0:
			return seen, deeper
		case !deeper && !entries[i].IsDir():
			return seen, false
		case !deeper || !entries[i].IsDir():
			return "", false
		}
		dir, rest = path.Join(dir, part), below
	}
}
