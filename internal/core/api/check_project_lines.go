package coreapi

// Whether the project's own config still loads what is placed, where the
// tool's build answers the line that does (spec S14). The line is the one init
// prints, so the file and the place looked at are those a person was told. A
// place that names nothing of ours, or a config that is gone with no tracked
// file that may be one, is a finding for a tool that holds an active must rule
// there. Whatever may still load it is a row.

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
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
		placed := path.Join(path.Dir(lineFile(c.l.Folder, l.File)), l.Target)
		if !c.places(tool, placed) {
			c.astray(tool, l, placed)
			continue
		}
		if _, err := fs.Stat(repo, placed); err != nil {
			continue // what is placed and not there is a finding already
		}
		rel := strings.TrimPrefix(placed, path.Join(c.l.Folder)+"/")
		_, unread, named := placedNamedIn(repo, c.l.Folder, places, rel)
		if named {
			continue
		}
		c.judgeLine(repo, tool, l, placed, unread)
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

// besideModule says what of a config that is a program the tool's entries do
// not: the import it lost, where it is the only one of its tool, and else which
// of the files the tool goes by.
func (c *placedCheck) besideModule(repo fs.FS, tool string, l plugin.AddLine) {
	file := lineFile(c.l.Folder, l.File)
	others := c.otherConfigs(repo, tool, file)
	if len(others) == 0 {
		c.lostImport(repo, tool, l)
		return
	}
	// one config alone that imports ours is the one the tool goes by
	if len(others) == 1 && missing(repo, file) {
		if text, err := readCapped(repo, others[0]); err == nil && strings.Contains(text, strings.TrimLeft(l.Target, "./")) {
			return
		}
	}
	must, _ := c.mustAt(tool, l)
	c.unjudged(tool, must, tool+": the rules placed for it may not be in force: "+otherConfig(strings.Join(others, ", "), tool)+
		"; the line imports "+l.Target+" and was asked for in "+file)
}

// lostImport adds the finding of a program that no longer names what l imports,
// or imports it under a name nothing uses, and in which a must rule of tool was found not held, with the lines init
// prints. With every rule held it may load it by another road, so nothing is
// said.
func (c *placedCheck) lostImport(repo fs.FS, tool string, l plugin.AddLine) {
	file := lineFile(c.l.Folder, l.File)
	text, err := readCapped(repo, file)
	if err != nil {
		return
	}
	named, unused := importUse(string(text), strings.TrimPrefix(l.Target, "./"))
	if named && unused == "" {
		return
	}
	must, _ := c.mustAt(tool, l)
	off := func(f model.GateFinding) bool {
		return f.Kind == model.GateToolConfig && f.File == file && slices.Contains(must, f.Rule)
	}
	if !slices.ContainsFunc(c.out.Findings, off) {
		return
	}
	// a second import of one file takes a second name
	n := 1
	for _, before := range c.lines[tool] {
		if before.File == l.File && before.Target != l.Target && before.Form == plugin.LineFormModule {
			n++
		}
		if before.Target == l.Target && before.File == l.File {
			break
		}
	}
	add := moduleLines(tool, l.Target, n, wired{repo: projectFolder(repo, c.l.Folder)}, l.File)
	why := file + " does not import " + plugin.Shown(l.Target) +
		"; add " + add[0].Text + " (" + add[0].Where + ") and " + add[1].Text + " (" + add[1].Where + ")"
	fix := "add the lines to " + file
	if named {
		why = file + " imports " + plugin.Shown(l.Target) + " and does not use " + plugin.Shown(unused) +
			"; add ..." + plugin.Shown(unused) + ", (" + add[1].Where + ")"
		fix = "add the line to " + file
	}
	c.out.Findings = append(c.out.Findings, gateFinding(model.GateWiringMissing, "the config of "+tool, file, 0,
		tool+": the rules placed for it are not in force: "+why, fix))
}

// judgeLine adds the finding or the row of the one line l, which loads placed.
// A row is escaped as it is shown, so its parts go in as they are, and a
// finding is escaped here, whole.
// With another config of the tool there it is a row, unless every config there
// loads what is placed, or none does and each was read: then whichever the tool
// goes by loads nothing of it. unread are the hook, CI and package files that
// may name what is placed and could not be read: with one, there is no finding.
func (c *placedCheck) judgeLine(repo fs.FS, tool string, l plugin.AddLine, placed string, unread []string) {
	must, held := c.mustAt(tool, l)
	if !held {
		return
	}
	file := lineFile(c.l.Folder, l.File)
	state, why := readLineAt(c.ask.TOML, repo, file, l, l.At, placed)
	others := c.otherConfigs(repo, tool, file)
	// a config of the tool's own run holds the same keys below config
	silent := slices.DeleteFunc(slices.Clone(others), func(other string) bool {
		top, _ := readLineAt(c.ask.TOML, repo, other, l, l.At, placed)
		below, _ := readLineAt(c.ask.TOML, repo, other, l, "/config"+l.At, placed)
		return top == lineLoads || below == lineLoads
	})
	only := state == lineGone && len(others) == 1
	if len(silent) == 0 && (state == lineLoads || only) {
		return
	}
	row := tool + ": the rules placed for it may not be in force: "
	none := (state == lineGone || state == lineEmpty) && len(must) > 0 && namesNone(c.ask.TOML, repo, others, l, placed)
	if len(others) > 0 && !none {
		c.unjudged(tool, must, row+otherConfig(strings.Join(others, ", "), tool)+"; the line is "+l.Target+
			" at "+l.At+", asked for in "+file)
		return
	}
	paste := "; add " + l.Target + " to " + file + " at " + l.At
	if state == lineMayLoad && why == file+onlyRefersSaid {
		paste = "; add it to the configs " + file + " refers to"
	}
	switch state {
	case lineMayLoad:
	case lineGone:
		why = file + " is not there"
	default:
		why = file + " at " + l.At + " does not name " + placed
	}
	finding := state != lineMayLoad && len(must) > 0
	doubt := ""
	switch {
	case !finding:
	case len(unread) > 0:
		doubt = "; not known, since " + strings.Join(unread, "; ")
	case state == lineGone:
		doubt = c.elsewhere(repo, tool, file, others)
	}
	if state == lineGone && doubt == "" {
		why += ", so nothing loads " + placed
	}
	if len(others) > 0 {
		there := strings.Join(others, ", ")
		why += ", nor does " + there
		paste += "; " + otherConfig(there, tool)
	}
	if !finding || doubt != "" {
		c.unjudged(tool, must, row+why+doubt+paste)
		return
	}
	c.out.Findings = append(c.out.Findings, gateFinding(model.GateWiringMissing, "the config of "+tool, file, 0,
		plugin.Shown(tool+": the rules placed for it are not in force: "+why+paste), "add the line to "+file))
}

// missing says whether no file is at name.
func missing(repo fs.FS, name string) bool {
	_, err := fs.Stat(repo, name)
	return errors.Is(err, fs.ErrNotExist)
}
