package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// above adds a finding for each config of tool that stands at the root of the
// repository, where the project is a folder of it, the tool's plugin says the
// tool takes its config from there too, and second would give the finding in a
// project at the root. Only names are looked for: no config there is read, and
// no link is followed.
func (c *placedCheck) above(repo fs.FS, tool string) {
	m := c.from.manifests[tool]
	s := c.from.settings[tool]
	if c.l.Folder == "" || m.Config == nil || m.Config.AtRepository == nil || s == nil || s.Argv == nil {
		return
	}
	words := "the words that name its placed file"
	if i := slices.IndexFunc(s.Argv.Argv, func(w string) bool { return strings.HasPrefix(w, "-") }); i >= 0 {
		words, _, _ = strings.Cut(s.Argv.Argv[i], "=")
	}
	said := map[string]bool{}
	for _, name := range c.from.spellings(tool, m.Config.Files) {
		stop, onWay, err := c.atRoot(repo, name)
		if err != nil {
			c.unjudgedTool(tool, "a config of "+tool+" at the repository's root was not looked for, "+plugin.Shown(name)+": "+err.Error())
			continue
		}
		if stop == "" || said[stop] {
			continue
		}
		said[stop] = true
		// the lock may name the file as the plugin spells it, where the disk
		// takes that for the spelling it shows; behind a link no file was seen
		if c.placedAbove(stop) || !onWay && c.placedAbove(name) {
			continue
		}
		msg := tool + " takes " + plugin.Shown(stop) + " when it runs without " + plugin.Shown(words)
		fix := "delete it, so that the placed file is the one config of " + tool
		if own, ok := c.from.owns[tool]; ok {
			fix = "move its lines to " + path.Join(c.l.Folder, ".gragas", presetsDir, tool, own) + " and delete it"
		}
		if onWay {
			msg = "gragas doesn't look behind " + plugin.Shown(stop) + " for a config of " + tool
			fix = "make it a folder of the repository's own"
		}
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, "file "+stop, stop, 0, msg, fix))
	}
}

// atRoot is stands from the repository's root, with the error of a folder that
// couldn't be listed handed back.
func (c *placedCheck) atRoot(repo fs.FS, name string) (stop string, onWay bool, err error) {
	dir := "."
	for rest := name; ; {
		part, below, deeper := strings.Cut(rest, "/")
		entries, err := fs.ReadDir(repo, dir)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("the repository's root: %w", err)
		}
		i := c.entryFor(dir, entries, part)
		if i < 0 {
			return "", false, nil
		}
		at := path.Join(dir, entries[i].Name())
		switch {
		case entries[i].Type()&fs.ModeSymlink != 0:
			return at, deeper, nil
		case !deeper && !entries[i].IsDir():
			return at, false, nil
		case !deeper || !entries[i].IsDir():
			return "", false, nil
		}
		dir, rest = at, below
	}
}

// placedAbove says whether the lock of a gragas project at the repository's
// root holds the file at: that project placed it, and it is no config of
// anybody's own. A lock that can't be read counts as none, and is said once.
func (c *placedCheck) placedAbove(at string) bool {
	if c.rootLock == nil {
		c.rootLock = &model.LockRecord{}
		data, err := c.tree.ReadWithin(c.l.Root, projectLockPath, project.MaxToolFile, port.SoleName)
		var lock model.LockRecord
		if err == nil {
			lock, err = project.ReadLockRecord(projectLockPath, data)
		}
		switch {
		case err == nil:
			c.rootLock = &lock
		case !errors.Is(err, fs.ErrNotExist):
			c.unchecked("the lock at the repository's root can't be read, so no file there counts as one a project at the root placed: " + err.Error())
		}
	}
	return slices.ContainsFunc(c.rootLock.Tools, func(h model.LockFile) bool { return h.Path == at })
}
