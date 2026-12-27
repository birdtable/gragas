package coreapi

// Whether the project's own config still loads what is placed, where the
// tool's build answers the line that does (spec S14). The line is the one init
// prints, so the file and the place looked at are those a person was told. A
// place that names nothing of ours, or a config that is gone, is a finding for
// a tool that holds an active must rule. Whatever may still load it is a row.

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// onlyRefersSaid is why a line in a config that only refers to others loads
// nothing.
const onlyRefersSaid = " compiles no file itself and refers to others, which a line in it does not reach"

// otherConfig says that the project has another config of the tool than the
// one a line names, and that which the tool goes by is not known here.
func otherConfig(there, tool string) string {
	return there + " is a config of " + tool + " too, and " + tool + " may go by one of the two alone: find out which, and keep this line and your own settings in that one"
}

// judgeLines judges each line of tool's build that names a place of a config,
// and says whether there was one. An import of a program is not a place: its
// entries are judged.
func (c *placedCheck) judgeLines(repo fs.FS, places []string, tool string) bool {
	judged := false
	for _, l := range c.lines[tool] {
		if strings.Contains(l.Target, "{") {
			continue
		}
		if l.At == "" || l.Form == plugin.LineFormModule {
			c.besideModule(repo, tool, l)
			continue
		}
		judged = true
		placed := path.Join(c.l.Folder, path.Dir(l.File), l.Target)
		if _, err := fs.Stat(repo, placed); err != nil {
			continue // what is placed and not there is a finding already
		}
		rel := strings.TrimPrefix(placed, path.Join(c.l.Folder)+"/")
		if _, _, named := placedNamedIn(repo, c.l.Folder, places, rel); named {
			continue
		}
		c.judgeLine(repo, tool, l, placed)
	}
	return judged
}

// lineState is what one config says of a placed file.
type lineState int

const (
	lineGone lineState = iota
	lineLoads
	lineMayLoad
	lineEmpty
)

// otherConfigs are the configs of tool that are there beside file.
func (c *placedCheck) otherConfigs(repo fs.FS, tool, file string) []string {
	var others []string
	for _, s := range c.sources {
		for _, name := range s.Files {
			other := path.Join(path.Dir(file), name)
			if s.Tool == tool && other != file && !missing(repo, other) && !slices.Contains(others, other) {
				others = append(others, other)
			}
		}
	}
	return others
}

// besideModule adds the row of a config that is a program and is not the only
// one of its tool. What it loads is judged by the tool's entries, so here only
// which of the files the tool goes by is said.
func (c *placedCheck) besideModule(repo fs.FS, tool string, l plugin.AddLine) {
	file := path.Join(c.l.Folder, l.File)
	others := c.otherConfigs(repo, tool, file)
	if len(others) == 0 {
		return
	}
	// one config alone that imports ours is the one the tool goes by
	if len(others) == 1 && missing(repo, file) {
		if text, err := readCapped(repo, others[0]); err == nil && strings.Contains(text, strings.TrimLeft(l.Target, "./")) {
			return
		}
	}
	c.unchecked(tool + ": the rules placed for it may not be in force: " + otherConfig(strings.Join(others, ", "), tool) +
		"; the line imports " + plugin.Shown(l.Target) + " and was asked for in " + file)
}

// judgeLine adds the finding or the row of the one line l, which loads placed.
// With another config of the tool there it is a row, unless every config there
// loads what is placed, or none does and each was read: then whichever the tool
// goes by loads nothing of it.
func (c *placedCheck) judgeLine(repo fs.FS, tool string, l plugin.AddLine, placed string) {
	file := path.Join(c.l.Folder, l.File)
	state, why := readLineAt(repo, file, l, l.At, placed)
	others := c.otherConfigs(repo, tool, file)
	// a config of the tool's own run holds the same keys below config
	silent := slices.DeleteFunc(slices.Clone(others), func(other string) bool {
		top, _ := readLineAt(repo, other, l, l.At, placed)
		below, _ := readLineAt(repo, other, l, "/config"+l.At, placed)
		return top == lineLoads || below == lineLoads
	})
	only := state == lineGone && len(others) == 1
	if len(silent) == 0 && (state == lineLoads || only) {
		return
	}
	row := tool + ": the rules placed for it may not be in force: "
	_, must := c.rulesOf(tool)
	none := (state == lineGone || state == lineEmpty) && len(must) > 0 && namesNone(repo, others, l, placed)
	if len(others) > 0 && !none {
		c.unchecked(row + otherConfig(strings.Join(others, ", "), tool) + "; the line is " + plugin.Shown(l.Target) +
			" at " + plugin.Shown(l.At) + ", asked for in " + file)
		return
	}
	paste := "; add " + plugin.Shown(l.Target) + " to " + file + " at " + plugin.Shown(l.At)
	if state == lineMayLoad && why == file+onlyRefersSaid {
		paste = "; add it to the configs " + file + " refers to"
	}
	switch {
	case state == lineMayLoad:
	case state == lineGone:
		why = file + " is not there, so nothing loads " + placed
	default:
		why = file + " at " + plugin.Shown(l.At) + " does not name " + placed
	}
	if len(others) > 0 {
		there := strings.Join(others, ", ")
		why += ", nor does " + there
		paste += "; " + otherConfig(there, tool)
	}
	if state == lineMayLoad || len(must) == 0 {
		c.unchecked(row + why + paste)
		return
	}
	c.out.Findings = append(c.out.Findings, gateFinding(model.GateWiringMissing, "the config of "+tool, file, 0,
		tool+": the rules placed for it are not in force: "+why+paste, "add the line to "+file))
}

// namesNone says whether each of the configs others was read and names nothing
// at the line's place, nor at that place below config. A program is not read.
func namesNone(repo fs.FS, others []string, l plugin.AddLine, placed string) bool {
	for _, other := range others {
		switch path.Ext(other) {
		case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
			return false
		}
		top, _ := readLineAt(repo, other, l, l.At, placed)
		below, _ := readLineAt(repo, other, l, "/config"+l.At, placed)
		if top != lineEmpty || below != lineEmpty {
			return false
		}
	}
	return true
}

// readLineAt is what the config file says at the pointer at of placed, and why
// where it may load it all the same.
func readLineAt(repo fs.FS, file string, l plugin.AddLine, at, placed string) (lineState, string) {
	may := func(why string) (lineState, string) { return lineMayLoad, file + why }
	text, err := readCapped(repo, file)
	switch {
	case err != nil && linked(repo, file):
		return may(" is a link or is reached through one, which check does not follow")
	case err != nil && (underAFile(repo, file) || missing(repo, file)):
		return lineGone, ""
	case err != nil:
		return may(" could not be read: " + err.Error())
	}
	if ext := path.Ext(file); ext == ".json" || ext == ".jsonc" {
		text = blankComments(text)
	}
	v, err := ordered.ParseAliased([]byte(text))
	if err != nil {
		return may(" could not be read: " + err.Error())
	}
	if onlyRefers(v) {
		return may(onlyRefersSaid)
	}
	for step := range strings.SplitSeq(strings.TrimPrefix(at, "/"), "/") {
		doc, ok := v.(*ordered.Map)
		if !ok {
			break
		}
		v, _ = doc.Get(strings.ReplaceAll(strings.ReplaceAll(step, "~1", "/"), "~0", "~"))
		if v == nil {
			return lineEmpty, ""
		}
	}
	items, ok := pathsOf(v)
	if !ok {
		return may(" at " + plugin.Shown(at) + " is neither a path nor a list of them")
	}
	state, why := judgeItems(path.Dir(file), items, l, at, placed)
	if state == lineMayLoad {
		return may(why)
	}
	return state, ""
}

// onlyRefers says whether the config v compiles no file of its own and only
// points at others, so that a line in it puts nothing in force.
func onlyRefers(v any) bool {
	top, ok := v.(*ordered.Map)
	if !ok {
		return false
	}
	files, _ := top.Get("files")
	list, ok := files.([]any)
	_, refers := top.Get("references")
	return ok && len(list) == 0 && refers
}

// pathsOf are the paths of a value that is one or a list of them.
func pathsOf(v any) ([]string, bool) {
	switch got := v.(type) {
	case nil:
		return nil, true
	case string:
		return []string{got}, true
	case []any:
		var out []string
		for _, item := range got {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out, true
	default:
		return nil, false
	}
}

// judgeItems says what the paths items, written in the folder dir, do about
// placed.
func judgeItems(dir string, items []string, l plugin.AddLine, at, placed string) (lineState, string) {
	state, why := lineEmpty, ""
	for _, item := range items {
		switch {
		case holdsPlaced(dir, item, placed):
			return lineLoads, ""
		case mayReach(dir, item, placed) && strings.ContainsAny(item, "*?["):
			state, why = lineMayLoad, " at "+plugin.Shown(at)+" has a pattern that may reach "+placed
		// a list of folders loads no other folder. A file or a package named
		// may be the project's own and extend ours.
		case l.Form != plugin.LineFormList && item != "":
			state, why = lineMayLoad, " at "+plugin.Shown(at)+" names "+plugin.Shown(item)+", which may load "+placed
		}
	}
	return state, why
}

// missing says whether no file is at name.
func missing(repo fs.FS, name string) bool {
	_, err := fs.Stat(repo, name)
	return errors.Is(err, fs.ErrNotExist)
}
