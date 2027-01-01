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

	"github.com/birdtable/gragas/internal/canon"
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
	// its direction: it ends or is listed as its rule's strength says
	asBefore bool
	// folders are those the line holds in, none for all of its comparison
	folders []string
	// file is the file the line is in, and handed whether compare was given it
	file   string
	handed bool
}

// noteWeaker keeps the weaker line of tool, whose finding was added last, for
// the record to be held against. files are the own files compared.
func (c *placedCheck) noteWeaker(tool string, files []plugin.File, line plugin.CompareLine) {
	found := weakerFound{tool: tool, rule: line.Rule, at: line.Line, onFinding: len(c.out.Findings) - 1, asBefore: line.Looser == nil, folders: line.Folders, file: line.File,
		handed: slices.ContainsFunc(files, func(f plugin.File) bool { return f.Path == line.File })}
	if !found.asBefore {
		found.lines = weakerOf(tool, line, files, string(c.l.Root))
	}
	c.weak = append(c.weak, found)
	c.noteLocked(ownWeaker{rule: line.Rule, file: line.File, line: line.Line, unsure: line.Looser == nil})
}

// noteLocked keeps k for the locked rules, where the check holds any.
func (c *placedCheck) noteLocked(k ownWeaker) {
	if c.weakerSeen != nil {
		c.weakerSeen[k] = true
	}
}

// weakerOf is what the record holds of line, which the plugin of tool named: a
// line of a file by its text and value, and a config that is code, which has no
// line, by the value in force, once for each folder it holds in. A line
// of no rule is held with an empty rule. There is none of a text that was not
// read, and of no value or one
// that holds a login or the project's place on this machine, since the record
// is committed, and a line kept without its value could be loosened unseen.
func weakerOf(tool string, line plugin.CompareLine, files []plugin.File, root string) []project.WeakerLine {
	theirs := canonText(line.Theirs)
	if theirs == "" || textLogin(theirs) || namesPlace(line.Theirs, root) {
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

// noteGaps keeps a file of tool that got did not read, and apart from it one
// that was read and not seen whole.
func (c *placedCheck) noteGaps(tool string, got plugin.CompareResponse) {
	if len(got.Unread) > 0 {
		c.gap(tool)
	}
	if len(got.Unseen) > 0 {
		if c.unseen == nil {
			c.unseen = map[string]bool{}
		}
		c.unseen[tool] = true
	}
}

// gap keeps that a file of tool, or a folder of its, was not compared.
func (c *placedCheck) gap(tool string) {
	if c.gaps == nil {
		c.gaps = map[builtEntry]bool{}
	}
	c.gaps[builtEntry{tool: tool}] = true
}

// weighRecord holds the weaker lines of this check against the record: each
// finding is marked as a recorded line or a new one, and c.recorded takes the
// entries of a file that takeRecorded finds recorded.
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

// takeRecorded puts into c.recorded each entry of a file whose every weaker
// line is recorded, as kept says of c.weak, where the comparison of its tool
// left no file unread and no such rule missing that they don't explain. The
// file is a placed one as built, or one of the project's own that compare was
// handed. Of the latter, and of a placed one beside a part nobody saw, only a
// rule that a value records as off and that is found off is taken
// (offAsRecorded).
func (c *placedCheck) takeRecorded(kept []bool, explained map[builtEntry]bool) {
	all := map[builtEntry]bool{}
	take := func(e builtEntry, ok bool) {
		before, seen := all[e]
		all[e] = ok && (before || !seen)
	}
	for i, w := range c.weak {
		// a line of no rule excuses itself and no entry of a file
		if w.rule == "" {
			continue
		}
		rule := builtEntry{tool: w.tool, rule: w.rule}
		ok, missing := explained[rule]
		whole := kept[i] && !c.gaps[builtEntry{tool: w.tool}] && (ok || !missing)
		off := whole && !c.uncompared[w.tool] && c.offAsRecorded(rule, w.lines)
		own := w.handed
		for _, b := range c.built[w.tool] {
			e := builtEntry{w.tool, w.rule, path.Join(c.l.Folder, b.Path())}
			own = own && e.file != w.file
			if c.asBuilt[e.file] {
				take(e, whole && (!c.unseen[w.tool] || off))
			}
		}
		if own {
			take(builtEntry{w.tool, w.rule, w.file}, off)
		}
	}
	for e, ok := range all {
		if ok && c.recorded != nil {
			c.recorded[e] = true
		}
	}
}

// offAsRecorded says whether the entry of rule is off, and off is what lines,
// all values of a config that is code, record of it. A finding carries no value, so this holds only of a rule bound
// to one key, which a weaker line need not name, with every placed file of the
// tool as built.
func (c *placedCheck) offAsRecorded(rule builtEntry, lines []project.WeakerLine) bool {
	keys := slices.Compact(slices.Sorted(slices.Values(c.boundKeys[rule])))
	placed := c.built[rule.tool]
	if len(keys) != 1 || len(lines) == 0 || len(placed) == 0 {
		return false
	}
	for _, b := range placed {
		if !c.asBuilt[path.Join(c.l.Folder, b.Path())] {
			return false
		}
	}
	// a line with a number is held by its text, not by the folders it holds in
	if slices.ContainsFunc(lines, func(l project.WeakerLine) bool { return l.Text != "" || !saysOff(l.Theirs) }) {
		return false
	}
	found := false
	for _, j := range c.judgedEntries {
		if j.Tool != rule.tool || j.Rule != rule.rule || j.Key != keys[0] || j.Why == "" {
			continue
		}
		if j.Why != whyOff {
			return false
		}
		found = true
	}
	return found
}

// saysOff says whether text, the canonical form of a value, turns a rule off
// altogether: the word itself, or a setting whose severity it is and that holds
// nothing but a severity, a value and options. Any other member may limit it.
func saysOff(text string) bool {
	v, err := canon.Decode([]byte(text))
	if err != nil {
		return false
	}
	if o, ok := v.(canon.Object); ok {
		for k := range o {
			if k != "severity" && k != "value" && k != "options" {
				return false
			}
		}
		v = o["severity"]
	}
	return v == canon.String("off")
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
		out = out.Renamed(project.CurrentIDs(c.in.book.Rules))
	}
	if err != nil {
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, "file "+file, file, 0,
			"no line of it is taken as recorded: "+c.say(err.Error()), "put "+file+" back as git has it"))
	}
	return out, true, err == nil
}
