package coreapi

// Whether anything names a placed file (spec S14). A tool that cannot extend
// an installed build runs by its placed file only where the project points it
// there, in one of the forms its manifest's setting says: a place in the
// tool's own config, or words of the command line that runs it. gragas names
// no tool here: the form is the manifest's, the config's names are the readers
// table's and the files looked in are the tier table's. Each answer is a row
// that names no tool, so it ends no run.

import (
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
func (c *placedCheck) namedFiles(repo fs.FS) {
	var places []string
	for _, wired := range c.ask.Tiers.table.Wired {
		places = append(places, wired...)
	}
	if len(places) == 0 {
		return
	}
	places = append(places, c.ask.Tiers.table.Taskfiles...)
	places = append(places, npmScriptsFile)
	slices.Sort(places)
	places = slices.Compact(places)
	for _, tool := range c.tools() {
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
		c.namedFile(repo, places, tool, s, rel)
	}
}

// namedFile looks for the one placed file rel of tool.
func (c *placedCheck) namedFile(repo fs.FS, places []string, tool string, s *plugin.Setting, rel string) {
	at := path.Join(c.l.Folder, rel)
	read, unread, named := placedNamedIn(repo, c.l.Folder, places, rel)
	if named {
		return
	}
	line := c.ask.Line
	if line == nil {
		line = plainWords
	}
	lines, err := settingLines(tool, s, line)
	if err != nil {
		c.unchecked(tool + ": whether " + at + " is named was not checked: " + err.Error())
		return
	}
	paste := "; add to " + lines[0].Where + ": " + lines[0].Text
	if s.At != nil {
		c.loadedAt(repo, tool, s.At, at, unread, paste)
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
	c.unchecked(tool + ": " + at + " is named in none of the files check looks at (" + looked +
		"), so check can't tell whether its rules are in force here" + paste)
}

// unnamedUnknown is the row for a placed file that no file read names, where
// one could not be read.
func (c *placedCheck) unnamedUnknown(tool, placed string, unread []string) {
	c.unchecked(tool + ": whether " + placed + " is named is not known: " + strings.Join(unread, "; "))
}

// placedNamedIn says whether a file of places holds the path rel of the project
// in folder, comments aside, with the files it read and why any was not.
func placedNamedIn(repo fs.FS, folder string, places []string, rel string) (read, unread []string, named bool) {
	files, unread := wiredFiles(repo, folder, places)
	for _, file := range files {
		text, err := readCapped(repo, file)
		switch {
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

// namesPath says whether a line of text, up to its comment, names rel for the
// project in folder. A path written under another folder is another project's;
// one under a variable, an absolute path or .. can't be told and counts.
func namesPath(text, folder, rel string) bool {
	for l := range strings.SplitSeq(text, "\n") {
		l = uncommented(l)
		for i := 0; ; {
			j := strings.Index(l[i:], rel)
			if j < 0 {
				break
			}
			if at := i + j; ownPrefix(l[:at], folder) {
				return true
			}
			i += j + len(rel)
		}
	}
	return false
}

// uncommented is line up to its comment, which a # opens at the start of the
// line or after a blank, as in a shell and in YAML.
func uncommented(line string) string {
	for i := range len(line) {
		if line[i] == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
			return line[:i]
		}
	}
	return line
}

// ownPrefix says whether what stands before a placed path leaves it this
// project's.
func ownPrefix(before, folder string) bool {
	start := len(before)
	for start > 0 && pathByte(before[start-1]) {
		start--
	}
	prefix := before[start:]
	if start > 0 && strings.IndexByte("$})%", before[start-1]) >= 0 {
		return true
	}
	if prefix == "" || strings.HasPrefix(prefix, "/") || slices.Contains(strings.Split(prefix, "/"), "..") {
		return true
	}
	clean := path.Join(prefix)
	return clean == "." || clean == folder
}

// pathByte says whether b is part of a path written bare.
func pathByte(b byte) bool {
	return b == '/' || b == '.' || b == '_' || b == '-' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

// loadedAt reads the one place of tool's config that at names, for a placed
// file that no file read names, and adds a row when the place does not list it
// or cannot be read. unread is why a file that may name it was not read.
func (c *placedCheck) loadedAt(repo fs.FS, tool string, at *plugin.SettingAt, placed string, unread []string, paste string) {
	unknown := func(why string) {
		c.unchecked(tool + ": whether " + placed + " is loaded is not known: " + why)
	}
	var names []string
	for _, r := range c.ask.Readers.Rows {
		if r.Tool == tool {
			names = append(names, r.Files...)
		}
	}
	if len(names) == 0 {
		unknown("no config file of " + tool + " is known here")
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
		for _, item := range items {
			if holdsPlaced(path.Dir(config), item, placed) {
				return
			}
		}
		found = config + " at " + plugin.Shown(at.At) + " does not load " + placed + ", and none of the files check looks at names it"
	}
	if len(unread) > 0 {
		c.unnamedUnknown(tool, placed, unread)
		return
	}
	c.unchecked(tool + ": " + found + ", so check can't tell whether its rules are in force here" + paste)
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

// holdsPlaced says whether item, a path a config in dir writes, is the placed
// file or a folder that holds it inside .gragas/: a tool that walks a folder
// passes over a hidden one below it. A path that can't be resolved counts
// when it ends the same way.
func holdsPlaced(dir, item, placed string) bool {
	unresolved := strings.HasPrefix(item, "/") || strings.ContainsAny(item, "$%{}")
	full := path.Join(dir, item)
	if unresolved {
		full = path.Join(item)
	}
	for p := placed; strings.Contains(p, ".gragas"); p = path.Dir(p) {
		if full == p || unresolved && strings.HasSuffix(full, "/"+p) {
			return true
		}
	}
	return false
}
