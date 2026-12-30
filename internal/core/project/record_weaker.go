package project

// The record of the lines of a project's own linter files that were weaker
// than a rule when they were set down (.gragas/baseline.jsonl): one canonical
// line of JSON for each, and one for each tool it was written for.

import (
	"bytes"
	"cmp"
	"errors"
	"slices"
)

// recordFormat is the format of a line of the record.
const recordFormat = 1

// recordName names the record in a refusal.
const recordName = "the record of weaker lines"

// The kinds of a line of the record: a tool it was written for, a weaker line
// by its text, and a weaker value of a config that is code, which has no line.
const (
	kindTool        = "tool"
	kindWeaker      = "weaker"
	kindWeakerValue = "weaker-value"
)

// WeakerLine is one weaker line: the Tool whose plugin named it, the rule it
// is weaker than and the file it is in, from the project's root. A line of a
// file is told by its Text and by Theirs, the value the plugin says, as the
// text may be the line of the key alone. A value of a config that is code is
// told by the Folder it holds in and by Theirs. Theirs is the value as
// canonical JSON. It holds no line number, so a line that moves in its file
// stays the same one.
type WeakerLine struct{ Tool, Rule, File, Text, Folder, Theirs string }

// WeakerRecord is the record: the tools it was written for, whose weaker lines
// it holds, none included, and those lines. A tool it does not name has not
// been written yet.
type WeakerRecord struct {
	Tools []string
	Lines []WeakerLine
}

// toolRow, textRow and valueRow are a line of each kind as the file holds it.
type toolRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
}

type textRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Text   string `json:"text"`
	Theirs string `json:"theirs"`
}

type valueRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Folder string `json:"folder"`
	Theirs string `json:"theirs"`
}

// recordRow is a line of any kind as it is read.
type recordRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Text   string `json:"text"`
	Folder string `json:"folder"`
	Theirs string `json:"theirs"`
}

// ParseWeakerRecord reads the record. An empty file names no tool. A tool a
// line names is one the record was written for. Every fault is a *FileError
// naming the file and line; a newer format is a *NewerFile.
func ParseWeakerRecord(file string, data []byte) (WeakerRecord, error) {
	var out WeakerRecord
	n := 0
	for raw := range bytes.Lines(data) {
		n++
		var row recordRow
		if _, err := readFile(file, recordName, recordFormat, raw, &row); err != nil {
			return WeakerRecord{}, atLine(err, n)
		}
		c := &faults{file: file, line: n}
		c.oneOf("", "kind", row.Kind, []string{kindTool, kindWeaker, kindWeakerValue})
		c.str("", "tool", row.Tool)
		l := WeakerLine{Tool: row.Tool, Rule: row.Rule, File: row.File, Theirs: row.Theirs}
		switch row.Kind {
		case kindWeaker:
			l.Text = row.Text
			c.str("", "text", row.Text)
		case kindWeakerValue:
			l.Folder = row.Folder
			if row.Folder != "" {
				c.path("", "folder", row.Folder)
			}
		}
		if row.Kind != kindTool {
			c.str("", "rule", row.Rule)
			c.path("", "file", row.File)
			c.str("", "theirs", row.Theirs)
			out.Lines = append(out.Lines, l)
		}
		if c.err != nil {
			return WeakerRecord{}, c.err
		}
		out.Tools = append(out.Tools, row.Tool)
	}
	slices.Sort(out.Tools)
	out.Tools = slices.Compact(out.Tools)
	return out, nil
}

// RenderWeakerRecord is the bytes of r: its tools by name, those of its lines
// among them, and then its lines by tool, file, rule, text, folder and value.
func RenderWeakerRecord(r WeakerRecord) ([]byte, error) {
	lines := slices.Clone(r.Lines)
	slices.SortFunc(lines, func(a, b WeakerLine) int {
		return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.File, b.File), cmp.Compare(a.Rule, b.Rule),
			cmp.Compare(a.Text, b.Text), cmp.Compare(a.Folder, b.Folder), cmp.Compare(a.Theirs, b.Theirs))
	})
	tools := slices.Clone(r.Tools)
	for _, l := range lines {
		tools = append(tools, l.Tool)
	}
	slices.Sort(tools)
	var rows []any
	for _, tool := range slices.Compact(tools) {
		rows = append(rows, toolRow{recordFormat, kindTool, tool})
	}
	for _, l := range lines {
		if l.Text == "" {
			rows = append(rows, valueRow{recordFormat, kindWeakerValue, l.Tool, l.Rule, l.File, l.Folder, l.Theirs})
			continue
		}
		rows = append(rows, textRow{recordFormat, kindWeaker, l.Tool, l.Rule, l.File, l.Text, l.Theirs})
	}
	var out []byte
	for _, row := range rows {
		data, err := render(recordName, row)
		if err != nil {
			return nil, err
		}
		out = append(out, data...)
	}
	return out, nil
}

// MatchWeaker holds now against record, one recorded line for one line:
// unrecorded is the place in now of each line with no record, gone each record
// with no line.
func MatchWeaker(record, now []WeakerLine) (unrecorded []int, gone []WeakerLine) {
	left := map[WeakerLine]int{}
	for _, l := range record {
		left[l]++
	}
	for i, l := range now {
		if left[l] > 0 {
			left[l]--
			continue
		}
		unrecorded = append(unrecorded, i)
	}
	for _, l := range record {
		if left[l] > 0 {
			left[l]--
			gone = append(gone, l)
		}
	}
	return unrecorded, gone
}

// atLine is err, a refusal of the one line that was read, said of line n of
// the file.
func atLine(err error, n int) error {
	if fe, ok := errors.AsType[*FileError](err); ok {
		fe.Line = n
	}
	if ne, ok := errors.AsType[*NewerFile](err); ok {
		ne.Line = n
	}
	return err
}
