package coreapi

// Whether anything names a placed file (spec S14). A tool that cannot extend
// an installed build runs by its placed file only where the project points it
// there, in one of the forms its manifest's setting says: a place in the
// tool's own config, or words of the command line that runs it. gragas names
// no tool here: the form is the manifest's, the config's names are the readers
// table's and the files looked in are the tier table's. An answer the
// project can end, where the tool holds a must rule, ends the run "not ready",
// save at a project's first check (unnamed); each other one is a row that names
// no tool and ends nothing.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// npmScriptsFile is the file whose scripts run tools in an npm project.
const npmScriptsFile = "package.json"

// namedFiles adds a row for each tool whose placed file, which the lock holds
// and the project has, nothing looked at names. A tier table with no file to
// look in reads none.
func (c *placedCheck) namedFiles(ctx context.Context, repo fs.FS) {
	places := c.lookedIn()
	looks := len(c.ask.Tiers.table.Wired) > 0
	if !looks {
		places = nil
	}
	for _, tool := range c.from.tools() {
		if c.judgeLines(repo, places, tool) || !looks || c.off[tool] {
			continue
		}
		s := c.from.settings[tool]
		var file string
		switch {
		case s == nil:
			continue
		case s.At != nil:
			file = s.At.File
		case s.Argv != nil:
			file = s.Argv.File
		default:
			continue
		}
		rel := project.PlaceFile{Tool: tool, Name: file}.Path()
		if !c.holds(rel) {
			continue
		}
		if _, err := fs.Stat(repo, path.Join(c.l.Folder, rel)); err != nil {
			continue // a placed file that is not there is a finding already
		}
		c.namedFile(ctx, repo, places, tool, s, rel)
	}
}

// lookedIn are the places of the files check reads for a project's commands.
func (c *placedCheck) lookedIn() []string { return c.ask.Tiers.commandPlaces() }

// commandPlaces are the places of the files that may hold a command of a
// project's.
func (t TierTable) commandPlaces() []string {
	var places []string
	for _, wired := range t.table.Wired {
		places = append(places, wired...)
	}
	places = append(places, t.table.Taskfiles...)
	places = append(places, npmScriptsFile)
	slices.Sort(places)
	return slices.Compact(places)
}

// namedFile looks for the one placed file rel of tool.
func (c *placedCheck) namedFile(ctx context.Context, repo fs.FS, places []string, tool string, s *plugin.Setting, rel string) {
	at := path.Join(c.l.Folder, rel)
	read, unread, named := placedNamedIn(repo, c.l.Folder, places, rel)
	if named {
		return
	}
	line := c.ask.Line
	if line == nil {
		line = plainWords
	}
	config := &plugin.ToolConfig{Files: c.configNames(tool)}
	lines, err := settingLines(tool, s, config, line, wired{repo: projectFolder(repo, c.l.Folder)})
	if err != nil {
		c.unchecked(tool + ": whether " + at + " is named was not checked: " + err.Error())
		return
	}
	// the place was looked for below the project's folder, and is said from the root
	if wl := &lines[0]; wl.Place.File != "" {
		wl.Place.File = path.Join(c.l.Folder, wl.Place.File)
		wl.Where = wl.Place.Words()
	}
	paste := "; " + addLine(lines[0], "put it in the tool's config yourself", lines[0].Text)
	if s.At != nil {
		c.loadedAt(repo, tool, s.At, at, unread, func(config, msg string) {
			c.unnamed(ctx, repo, tool, c.withConfigs(places, tool), config != "" || len(read) > 0, msg+paste)
		})
		return
	}
	if len(unread) > 0 {
		c.unnamedUnknown(tool, at, unread)
		return
	}
	looked := "no file it is looked for in is there"
	if len(read) > 0 {
		looked = strings.Join(read, ", ")
	}
	c.unnamed(ctx, repo, tool, places, len(read) > 0, tool+": "+at+" is named in none of the files check looks at ("+looked+
		"), so check can't tell whether its rules are in force here"+paste)
}

// configNames are the names tool looks for its config under. The sources hold
// a plugin-read tool's names too.
func (c *placedCheck) configNames(tool string) []string {
	var names []string
	for _, r := range c.sources {
		if r.Tool == tool {
			names = append(names, r.Files...)
		}
	}
	return names
}

// unnamedUnknown is the row for a placed file that no file read names, where
// one could not be read.
func (c *placedCheck) unnamedUnknown(tool, placed string, unread []string) {
	c.unjudgedTool(tool, tool+": whether "+placed+" is named is not known: "+strings.Join(unread, "; "))
}

// placedNamedIn says whether a file of places holds the path rel of the project
// in folder, comments aside, with the files it read and why any was not.
func placedNamedIn(repo fs.FS, folder string, places []string, rel string) (read, unread []string, named bool) {
	files, unread := wiredFiles(repo, folder, places)
	for _, file := range files {
		text, err := readCapped(repo, file)
		switch {
		case err != nil && linked(repo, file):
			unread = append(unread, file+" is a link or is reached through one, which check does not follow")
		case errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(repo, file):
		case errors.Is(err, errPastCap):
			unread = append(unread, file+" is larger than the read cap")
		case err != nil:
			unread = append(unread, err.Error())
		case namesPath(text, folder, rel):
			return read, unread, true
		default:
			read = append(read, file)
		}
	}
	return read, unread, false
}

// loadedAt reads the one place of tool's config that at names, for a placed
// file that no file read names, and adds a row when the place does not list it
// or cannot be read. unread is why a file that may name it was not read, and
// unnamed adds the row where nothing names it, for the config found, "" for none.
func (c *placedCheck) loadedAt(repo fs.FS, tool string, at *plugin.SettingAt, placed string, unread []string, unnamed func(config, msg string)) {
	unknown := func(why string) {
		c.unjudgedTool(tool, tool+": whether "+placed+" is loaded is not known: "+why)
	}
	names := c.configNames(tool)
	if len(names) == 0 {
		// the plugin names no config: nothing in the project ends this
		c.unchecked(tool + ": whether " + placed + " is loaded is not known: no config file of " + tool + " is known here")
		return
	}
	config, data, err := firstConfig(repo, c.l.Folder, names)
	if err != nil {
		unknown(err.Error())
		return
	}
	found := "no config of its own was found (" + strings.Join(names, ", ") + "), and none of the files check looks at names " + placed
	if config != "" {
		items, why := valuesAt(data, at)
		if why != "" {
			unknown(config + why)
			return
		}
		dir, pattern := path.Dir(config), false
		for _, item := range items {
			if holdsPlaced(dir, item, placed) {
				return
			}
			pattern = pattern || mayReach(dir, item, placed)
		}
		if pattern {
			unknown(config + " at " + plugin.Shown(at.At) + " has a pattern that may reach it")
			return
		}
		verb := " lists"
		if at.Form == plugin.WiringFormString {
			verb = " names"
		}
		found = config + " at " + plugin.Shown(at.At) + verb + " neither " + placed + " nor a folder that holds it, and none of the files check looks at names it"
	}
	if len(unread) > 0 {
		c.unnamedUnknown(tool, placed, unread)
		return
	}
	unnamed(config, tool+": "+found+", so check can't tell whether its rules are in force here")
}

// linked says whether name, or a folder above it, is a link.
func linked(repo fs.FS, name string) bool {
	for p := name; p != "."; p = path.Dir(p) {
		entries, err := fs.ReadDir(repo, path.Dir(p))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.Name() == path.Base(p) && e.Type()&fs.ModeSymlink != 0 {
				return true
			}
		}
	}
	return false
}

// firstConfig is the first of names that is there, under folder and then the
// repository's root, "" when none is.
func firstConfig(repo fs.FS, folder string, names []string) (string, []byte, error) {
	roots := []string{folder}
	if folder != "" && folder != "." {
		roots = append(roots, ".")
	}
	for _, root := range roots {
		for _, name := range names {
			file := path.Join(root, name)
			text, err := readCapped(repo, file)
			switch {
			case err != nil && linked(repo, file):
				return "", nil, errors.New(file + " is a link or is reached through one, which check does not follow")
			case errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(repo, file):
			case err != nil:
				return "", nil, fmt.Errorf("%s: %w", file, err)
			default:
				return file, []byte(text), nil
			}
		}
	}
	return "", nil, nil
}

// valuesAt is the texts a config holds at the pointer at names, none when
// nothing is there; why is why it cannot be read, to stand after the file.
func valuesAt(data []byte, at *plugin.SettingAt) (items []string, why string) {
	v, err := ordered.ParseAliased(data)
	if err != nil {
		return nil, " could not be read: " + err.Error()
	}
	for step := range strings.SplitSeq(strings.TrimPrefix(at.At, "/"), "/") {
		if v == nil {
			return nil, ""
		}
		doc, ok := v.(*ordered.Map)
		if !ok {
			return nil, ": " + plugin.Shown(at.At) + " is not below a mapping"
		}
		v, _ = doc.Get(strings.ReplaceAll(strings.ReplaceAll(step, "~1", "/"), "~0", "~"))
	}
	switch got := v.(type) {
	case nil:
		return nil, ""
	case string:
		if at.Form == plugin.WiringFormString {
			return []string{got}, ""
		}
	case []any:
		if at.Form == plugin.WiringFormList {
			for _, item := range got {
				if s, ok := item.(string); ok {
					items = append(items, s)
				}
			}
			return items, ""
		}
	}
	return nil, ": " + plugin.Shown(at.At) + " is not a " + string(at.Form)
}
