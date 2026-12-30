package coreapi

// The project's weaker lines against its record of them
// (.gragas/baseline.jsonl): a recorded one is listed and fails nothing, one
// with no record fails, whatever its rule's strength, and the record gains no
// line after it was first written.

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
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
	// folders are those the line holds in, none for all of its comparison
	folders []string
}

// missedRule is a rule one comparison found missing: its finding's place among
// the check's, the folders it is missing in and the places in c.weak of the
// weaker lines that comparison named of it.
type missedRule struct {
	rule      builtEntry
	folders   []string
	onFinding int
	lines     []int
}

// noteWeaker keeps the weaker line of tool, whose finding was added last, for
// the record to be held against. files are the own files compared.
func (c *placedCheck) noteWeaker(tool string, files []plugin.File, line plugin.CompareLine) {
	found := weakerFound{tool: tool, rule: line.Rule, at: line.Line, onFinding: len(c.out.Findings) - 1, asBefore: line.Looser == nil, folders: line.Folders}
	if !found.asBefore {
		found.lines = weakerOf(tool, line, files, string(c.l.Root))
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

// weakerOf is what the record holds of line, which the plugin of tool named: a
// line of a file by its text and value, and a config that is code, which has no
// line, by the value in force, once for each folder it holds in. There is none
// of a line of no rule, of a text that was not read, and of no value or one
// that holds a login or the project's place on this machine, since the record
// is committed, and a line kept without its value could be loosened unseen.
func weakerOf(tool string, line plugin.CompareLine, files []plugin.File, root string) []project.WeakerLine {
	theirs := canonText(line.Theirs)
	if line.Rule == "" || theirs == "" || textLogin(theirs) || namesPlace(line.Theirs, root) {
		return nil
	}
	if line.Line > 0 {
		text := heldText(files, line)
		if text == "" {
			return nil
		}
		return []project.WeakerLine{{Tool: tool, Rule: line.Rule, File: line.File, Text: text, Theirs: theirs}}
	}
	folders := line.Folders
	if len(folders) == 0 {
		folders = []string{""}
	}
	var out []project.WeakerLine
	for _, folder := range folders {
		out = append(out, project.WeakerLine{Tool: tool, Rule: line.Rule, File: line.File, Folder: folder, Theirs: theirs})
	}
	return out
}

// namesPlace says whether a string of v, or a key of it, holds the folder
// root, written with either slash.
func namesPlace(v canon.Value, root string) bool {
	if root == "" {
		return false
	}
	slashed := func(s string) string { return strings.ReplaceAll(s, `\`, "/") }
	holds := func(s string) bool { return strings.Contains(slashed(s), slashed(root)) }
	switch x := v.(type) {
	case canon.String:
		return holds(string(x))
	case canon.Array:
		return slices.ContainsFunc(x, func(e canon.Value) bool { return namesPlace(e, root) })
	case canon.Object:
		for k, e := range x {
			if holds(k) || namesPlace(e, root) {
				return true
			}
		}
	}
	return false
}

// noteGaps keeps a file of tool that got did not read or not see whole.
func (c *placedCheck) noteGaps(tool string, got plugin.CompareResponse) {
	if c.gaps == nil {
		c.gaps = map[builtEntry]bool{}
	}
	if len(got.Unread) > 0 || len(got.Unseen) > 0 {
		c.gaps[builtEntry{tool: tool}] = true
	}
}

// explained says of each rule that is missing whether the weaker lines that
// are kept, as kept says of c.weak, are all of why: each of its weaker lines is
// kept, each folder it is missing in is one such a line holds in, the tool left
// no file unread and its placed files are as built.
func (c *placedCheck) explained(kept []bool) map[builtEntry]bool {
	out := map[builtEntry]bool{}
	for _, m := range c.missed {
		before, seen := out[m.rule]
		out[m.rule] = (before || !seen) && c.covered(m) && c.wholly(m.rule, kept)
	}
	return out
}

// covered says whether each folder m is missing in is one a weaker line of its
// comparison holds in.
func (c *placedCheck) covered(m missedRule) bool {
	held := func(folder string) bool {
		return slices.ContainsFunc(m.lines, func(i int) bool {
			return len(c.weak[i].folders) == 0 || slices.Contains(c.weak[i].folders, folder)
		})
	}
	folders := m.folders
	if len(folders) == 0 {
		folders = []string{""}
	}
	return !slices.ContainsFunc(folders, func(f string) bool { return !held(f) })
}

// wholly says whether nothing of rule is left that the kept lines do not
// answer for. A rule with more than one entry of the tool may be missing for an
// entry no line names, so there the placed files' own judgement must find an
// entry off, and a kept line must name each it finds.
func (c *placedCheck) wholly(rule builtEntry, kept []bool) bool {
	if c.gaps[builtEntry{tool: rule.tool}] || len(c.built[rule.tool]) == 0 {
		return false
	}
	for _, b := range c.built[rule.tool] {
		if !c.asBuilt[path.Join(c.l.Folder, b.Path())] {
			return false
		}
	}
	var said []string
	for i, w := range c.weak {
		if w.tool != rule.tool || w.rule != rule.rule {
			continue
		}
		if !kept[i] {
			return false
		}
		for _, l := range w.lines {
			said = append(said, l.Text, l.Theirs)
		}
	}
	if c.entriesOf[builtEntry{tool: rule.tool, rule: rule.rule}] < 2 {
		return true
	}
	found := false
	for _, f := range c.judgedOff {
		if f.Tool != rule.tool || f.Rule != rule.rule {
			continue
		}
		if !slices.ContainsFunc(said, func(s string) bool { return namesKey(s, f.Key) }) {
			return false
		}
		found = true
	}
	return found
}

// entriesBound is how many entries of each tool bs binds each rule to.
func entriesBound(bs []audit.Binding) map[builtEntry]int {
	out := map[builtEntry]int{}
	for _, b := range bs {
		out[builtEntry{tool: b.Tool, rule: b.Rule}]++
	}
	return out
}

// namesKey says whether s holds key as a word of its own.
func namesKey(s, key string) bool {
	part := func(r rune) bool {
		return r == '-' || r == '_' || r == '/' || unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return key != "" && slices.Contains(strings.FieldsFunc(s, func(r rune) bool { return !part(r) && !strings.ContainsRune(key, r) }), key)
}

// weighRecord holds the weaker lines of this check against the record: each
// finding is marked as a recorded line or a new one, and c.recorded takes the
// entries of a built file whose every weaker line is recorded.
func (c *placedCheck) weighRecord(ctx context.Context) {
	file := path.Join(c.l.Folder, weakerRecordPath)
	record, there, read := c.weakerRecord(file)
	// the findings added here come after those the weaker lines name by place
	held := c.recordSinceBase(ctx, file, record, there)
	kept := recordedAmong(record.Lines, c.weak)
	explained := c.explained(kept)
	// what upgrade would leave: every line that can be recorded, recorded
	could := make([]bool, len(c.weak))
	for i, w := range c.weak {
		could[i] = len(w.lines) > 0
	}
	upgradable := c.explained(could)
	for i, w := range c.weak {
		f := &c.out.Findings[w.onFinding]
		switch {
		case kept[i]:
			f.Advisory, f.Recorded, f.Fix = true, true, ""
			f.Msg += "; it is recorded in " + file + ", so it fails nothing until it changes"
		case !w.asBefore:
			f.New = true
			// upgrade writes a tool's lines once, where no record ever named it
			ends, missing := upgradable[builtEntry{tool: w.tool, rule: w.rule}]
			if len(w.lines) > 0 && (ends || !missing) && read && !held.lost && !slices.Contains(record.Tools, w.tool) && !slices.Contains(held.tools, w.tool) {
				f.Fix += "; where it is to stay as it is, type gragas upgrade, which records the weaker lines that are there now"
			}
		}
	}
	for _, m := range c.missed {
		if explained[m.rule] {
			f := &c.out.Findings[m.onFinding]
			f.Advisory, f.Recorded, f.Fix = true, true, ""
			f.Msg += "; the weaker lines recorded in " + file + " are why, so it fails nothing while they stand"
		}
	}
	c.takeRecorded(kept, explained)
}

// recordedAmong says of each of found whether record holds all of it.
func recordedAmong(record []project.WeakerLine, found []weakerFound) []bool {
	// one line of one file is one record, however often it was named; values
	// with no line are one each, as two settings of a rule may say the same
	type named struct {
		line project.WeakerLine
		at   int
	}
	var lines []project.WeakerLine
	place := map[named]int{}
	of := make([][]int, len(found))
	for i, w := range found {
		for _, l := range w.lines {
			n, seen := place[named{l, w.at}]
			if !seen || w.at == 0 {
				n, lines = len(lines), append(lines, l)
				place[named{l, w.at}] = n
			}
			of[i] = append(of[i], n)
		}
	}
	unrecorded, _ := project.MatchWeaker(record, lines)
	out := make([]bool, len(found))
	for i := range found {
		out[i] = len(of[i]) > 0 && !slices.ContainsFunc(of[i], func(n int) bool { return slices.Contains(unrecorded, n) })
	}
	return out
}

// takeRecorded puts into c.recorded each entry of a built file whose every
// weaker line is recorded, as kept says of c.weak, where the comparison of its
// tool left no file unread and no such rule missing that they don't explain.
func (c *placedCheck) takeRecorded(kept []bool, explained map[builtEntry]bool) {
	all := map[builtEntry]bool{}
	for i, w := range c.weak {
		ok, missing := explained[builtEntry{tool: w.tool, rule: w.rule}]
		whole := kept[i] && !c.gaps[builtEntry{tool: w.tool}] && (ok || !missing)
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

// weakerRecord is the record at file, whether there is one, and whether it was
// read where there is. A record that cannot be read holds no line, and is a
// finding.
func (c *placedCheck) weakerRecord(file string) (out project.WeakerRecord, there, read bool) {
	data, there, why, err := readPlaced(c.tree, c.l.Root, file)
	if err == nil && why == "" && !there {
		return out, false, true
	}
	switch {
	case err != nil:
	case why != "":
		err = errors.New(file + " " + why)
	default:
		c.ask.read.noteBytes(file, data)
		out, err = project.ParseWeakerRecord(file, data)
	}
	if err != nil {
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, "file "+file, file, 0,
			"no weaker line is taken as recorded: "+c.say(err.Error()), "put "+file+" back as git has it"))
	}
	return out, true, err == nil
}

// recordAtBase is what the record at the merge base holds that upgrade must
// not write again: the tools it names, or all where the file was taken away.
type recordAtBase struct {
	tools []string
	lost  bool
}

// recordSinceBase holds the record to the one at the merge base, tool by tool,
// and adds a finding for each line a tool named there has gained, for each such
// tool the record no longer names, and for a record that is gone. A tool the
// base's record does not name may be written whole.
func (c *placedCheck) recordSinceBase(ctx context.Context, file string, now project.WeakerRecord, here bool) recordAtBase {
	unheld := func(why string) {
		c.unchecked("whether " + file + " gained a line or lost a tool since the merge base was not checked: " + c.say(why))
	}
	data, why, based, linked := fileAtBase(ctx, c.l, file, c.ask)
	switch {
	case !here && !based:
		// nothing says there ever was one
		return recordAtBase{}
	case !here && why == "":
		c.recordGone(file, file+" is at the merge base and not here: the record of weaker lines was taken away", "file "+file)
		return recordAtBase{lost: true}
	case linked != "":
		unheld(linked + " is a symbolic link at the merge base")
		return recordAtBase{}
	case why != "":
		unheld(why)
		return recordAtBase{lost: !here}
	case data == nil:
		return recordAtBase{}
	}
	base, err := project.ParseWeakerRecord(file+" at the merge base", data)
	if err != nil {
		unheld(err.Error())
		return recordAtBase{}
	}
	for _, tool := range base.Tools {
		if !slices.Contains(now.Tools, tool) {
			c.recordGone(file, file+" no longer names "+c.say(tool)+", as it does at the merge base", "record "+c.say(tool))
		}
	}
	added, _ := project.MatchWeaker(base.Lines, now.Lines)
	for _, i := range added {
		l := now.Lines[i]
		if !slices.Contains(base.Tools, l.Tool) {
			continue
		}
		f := ruleFinding(l.Rule, gateFinding(model.GateToolConfig, "record "+c.say(l.Rule), file, 0,
			file+" has a weaker line of "+c.say(l.Rule)+" in "+c.say(l.File)+" that it had not at the merge base",
			"take the line out of "+file+": the record only shrinks"))
		f.New = true
		c.out.Findings = append(c.out.Findings, f)
	}
	return recordAtBase{tools: base.Tools}
}

// recordGone adds the finding of a record, or of a tool's part in it, that was
// taken away, whose way out is to put it back.
func (c *placedCheck) recordGone(file, msg, name string) {
	f := gateFinding(model.GateToolConfig, name, file, 0, msg, "put "+file+" back as git has it")
	f.New = true
	c.out.Findings = append(c.out.Findings, f)
}
