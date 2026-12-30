package coreapi

// The project's weaker lines against its record of them
// (.gragas/baseline.jsonl): a recorded one is listed and fails nothing, one
// with no record fails, whatever its rule's strength, and the record gains no
// line after it was first written.

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// weakerRecordPath is the record's place below the pin's folder.
const weakerRecordPath = ".gragas/baseline.jsonl"

// weakerFound is one weaker line a comparison named: what the record would
// hold of it, none where nothing of it is recorded, the line it stands on and
// its finding's place among the check's.
type weakerFound struct {
	tool, rule    string
	lines         []project.WeakerLine
	at, onFinding int
	// asBefore is a line no record can be made of, since the plugin can't tell
	// its direction or only check asks it: it ends or is listed as its rule's
	// strength says
	asBefore bool
}

// noteWeaker keeps the weaker line of tool, whose finding was added last, for
// the record to be held against. files are the own files compared.
func (c *placedCheck) noteWeaker(tool string, files []plugin.File, line plugin.CompareLine) {
	found := weakerFound{tool: tool, rule: line.Rule, at: line.Line, onFinding: len(c.out.Findings) - 1, asBefore: line.Looser == nil}
	if !found.asBefore {
		found.lines = weakerOf(line, files, string(c.l.Root))
	}
	c.weak = append(c.weak, found)
}

// unrecordable keeps the weaker lines of tool as they were judged before there
// was a record: init can't compare them, so none could be recorded.
func (c *placedCheck) unrecordable(tool string) {
	for i, w := range c.weak {
		if w.tool == tool {
			c.weak[i].asBefore, c.weak[i].lines = true, nil
		}
	}
}

// weakerOf is what the record holds of line: a line of a file by its text, and
// a config that is code, which has no line, by the value in force, once for
// each folder it holds in. There is none of a line of no rule, of a text that
// was not read, and of no value or one that holds a login or the project's
// place on this machine, since the record is committed.
func weakerOf(line plugin.CompareLine, files []plugin.File, root string) []project.WeakerLine {
	if line.Rule == "" {
		return nil
	}
	if line.Line > 0 {
		text := heldText(files, line)
		if text == "" {
			return nil
		}
		return []project.WeakerLine{{Rule: line.Rule, File: line.File, Text: text}}
	}
	theirs := canonText(line.Theirs)
	if theirs == "" || textLogin(theirs) || root != "" && strings.Contains(theirs, root) {
		return nil
	}
	folders := line.Folders
	if len(folders) == 0 {
		folders = []string{""}
	}
	var out []project.WeakerLine
	for _, folder := range folders {
		out = append(out, project.WeakerLine{Rule: line.Rule, File: line.File, Folder: folder, Theirs: theirs})
	}
	return out
}

// noteGaps keeps what got could not hold of tool: a rule that is missing, and
// a file that was not read or not seen whole.
func (c *placedCheck) noteGaps(tool string, got plugin.CompareResponse) {
	if c.gaps == nil {
		c.gaps = map[builtEntry]bool{}
	}
	if len(got.Unread) > 0 || len(got.Unseen) > 0 {
		c.gaps[builtEntry{tool: tool}] = true
	}
	for _, m := range got.Missing {
		c.gaps[builtEntry{tool: tool, rule: m.Rule}] = true
	}
}

// weighRecord holds the weaker lines of this check against the record: each
// finding is marked as a recorded line or a new one, and c.recorded takes the
// entries of a built file whose every weaker line is recorded.
func (c *placedCheck) weighRecord(ctx context.Context) {
	file := path.Join(c.l.Folder, weakerRecordPath)
	record, there := c.weakerRecord(file)
	kept := recordedAmong(record, c.weak)
	for i, w := range c.weak {
		f := &c.out.Findings[w.onFinding]
		switch {
		case kept[i]:
			f.Advisory, f.Fix = true, ""
			f.Msg += "; it is recorded in " + file + ", so it fails nothing until it changes"
		case !w.asBefore:
			f.New = true
			if !there && len(w.lines) > 0 {
				f.Fix += "; where it is to stay as it is, type gragas init, which records the weaker lines that are there now"
			}
		}
	}
	c.takeRecorded(kept)
	c.recordSinceBase(ctx, file, record)
}

// recordedAmong says of each of found whether record holds all of it.
func recordedAmong(record []project.WeakerLine, found []weakerFound) []bool {
	// one line of one file is one record, however often it was named
	type named struct {
		line project.WeakerLine
		at   int
	}
	var lines []project.WeakerLine
	place := map[named]int{}
	for _, w := range found {
		for _, l := range w.lines {
			if _, seen := place[named{l, w.at}]; !seen {
				place[named{l, w.at}], lines = len(lines), append(lines, l)
			}
		}
	}
	unrecorded, _ := project.MatchWeaker(record, lines)
	out := make([]bool, len(found))
	for i, w := range found {
		out[i] = len(w.lines) > 0 && !slices.ContainsFunc(w.lines, func(l project.WeakerLine) bool {
			return slices.Contains(unrecorded, place[named{l, w.at}])
		})
	}
	return out
}

// takeRecorded puts into c.recorded each entry of a built file whose every
// weaker line is recorded, as kept says of c.weak, where the comparison of its
// tool left no file unread and no such rule missing.
func (c *placedCheck) takeRecorded(kept []bool) {
	all := map[builtEntry]bool{}
	for i, w := range c.weak {
		whole := kept[i] && !c.gaps[builtEntry{tool: w.tool}] && !c.gaps[builtEntry{tool: w.tool, rule: w.rule}]
		for _, b := range c.built[w.tool] {
			e := builtEntry{w.tool, w.rule, path.Join(c.l.Folder, b.Path())}
			if before, seen := all[e]; c.asBuilt[e.file] {
				all[e] = whole && (before || !seen)
			}
		}
	}
	for e, ok := range all {
		if ok && c.recorded != nil {
			c.recorded[e] = true
		}
	}
}

// weakerRecord is the lines of the record at file, and whether there is one. A
// record that cannot be read holds no line, and is a finding.
func (c *placedCheck) weakerRecord(file string) ([]project.WeakerLine, bool) {
	data, there, why, err := readPlaced(c.tree, c.l.Root, file)
	if err == nil && why == "" && !there {
		return nil, false
	}
	var out []project.WeakerLine
	switch {
	case err != nil:
		why = err.Error()
	case why != "":
		why = file + " " + why
	default:
		c.ask.read.noteBytes(file, data)
		if out, err = project.ParseWeakerRecord(file, data); err != nil {
			why = err.Error()
		}
	}
	if why != "" {
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, "file "+file, file, 0,
			"no weaker line is taken as recorded: "+c.say(why), "put "+file+" back as git has it"))
	}
	return out, true
}

// recordSinceBase adds a finding for each line the record has and the one at
// the merge base had not. A record the base has none of may be written whole.
func (c *placedCheck) recordSinceBase(ctx context.Context, file string, now []project.WeakerLine) {
	if len(now) == 0 {
		return
	}
	unheld := func(why string) {
		c.unchecked("whether a line was added to " + file + " since the merge base was not checked: " + c.say(why))
	}
	data, why, _, linked := fileAtBase(ctx, c.l, file, c.ask)
	switch {
	case linked != "":
		unheld(linked + " is a symbolic link at the merge base")
		return
	case why != "":
		unheld(why)
		return
	case data == nil:
		return
	}
	base, err := project.ParseWeakerRecord(file+" at the merge base", data)
	if err != nil {
		unheld(err.Error())
		return
	}
	added, _ := project.MatchWeaker(base, now)
	for _, i := range added {
		l := now[i]
		f := ruleFinding(l.Rule, gateFinding(model.GateToolConfig, "record "+c.say(l.Rule), file, 0,
			file+" has a weaker line of "+c.say(l.Rule)+" in "+c.say(l.File)+" that it had not at the merge base",
			"take the line out of "+file+": the record only shrinks"))
		f.New = true
		c.out.Findings = append(c.out.Findings, f)
	}
}
