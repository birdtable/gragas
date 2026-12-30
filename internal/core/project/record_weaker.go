package project

// The record of the lines of a project's own linter files that were weaker
// than a rule when they were set down (.gragas/baseline.jsonl): one canonical
// line of JSON for each.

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

// The kinds of a line of the record: a weaker line by its text, and a weaker
// value of a config that is code, which has no line.
const (
	kindWeaker      = "weaker"
	kindWeakerValue = "weaker-value"
)

// WeakerLine is one weaker line: the rule it is weaker than and the file it
// is in, from the project's root. A line of a file is told by its Text. A
// value of a config that is code is told by the Folder it holds in and by
// Theirs, the value as canonical JSON. It holds no line number, so a line that
// moves in its file stays the same one.
type WeakerLine struct{ Rule, File, Text, Folder, Theirs string }

// textRow and valueRow are a WeakerLine of each kind as the file holds it.
type textRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Text   string `json:"text"`
}

type valueRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Folder string `json:"folder"`
	Theirs string `json:"theirs"`
}

// recordRow is a line of either kind as it is read.
type recordRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Text   string `json:"text"`
	Folder string `json:"folder"`
	Theirs string `json:"theirs"`
}

// ParseWeakerRecord reads the record. An empty file holds no line. Every
// fault is a *FileError naming the file and line; a newer format is a
// *NewerFile.
func ParseWeakerRecord(file string, data []byte) ([]WeakerLine, error) {
	var out []WeakerLine
	n := 0
	for raw := range bytes.Lines(data) {
		n++
		var row recordRow
		if _, err := readFile(file, recordName, recordFormat, raw, &row); err != nil {
			return nil, atLine(err, n)
		}
		c := &faults{file: file, line: n}
		c.oneOf("", "kind", row.Kind, []string{kindWeaker, kindWeakerValue})
		c.str("", "rule", row.Rule)
		c.path("", "file", row.File)
		if row.Kind == kindWeakerValue {
			c.str("", "theirs", row.Theirs)
			if row.Folder != "" {
				c.path("", "folder", row.Folder)
			}
		} else {
			c.str("", "text", row.Text)
		}
		if c.err != nil {
			return nil, c.err
		}
		l := WeakerLine{Rule: row.Rule, File: row.File, Text: row.Text}
		if row.Kind == kindWeakerValue {
			l = WeakerLine{Rule: row.Rule, File: row.File, Folder: row.Folder, Theirs: row.Theirs}
		}
		out = append(out, l)
	}
	return out, nil
}

// RenderWeakerRecord is the bytes of the record of lines, by file, rule, text,
// folder and value.
func RenderWeakerRecord(lines []WeakerLine) ([]byte, error) {
	sorted := slices.Clone(lines)
	slices.SortFunc(sorted, func(a, b WeakerLine) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Text, b.Text),
			cmp.Compare(a.Folder, b.Folder), cmp.Compare(a.Theirs, b.Theirs))
	})
	var out []byte
	for _, l := range sorted {
		var row any = textRow{recordFormat, kindWeaker, l.Rule, l.File, l.Text}
		if l.Theirs != "" {
			row = valueRow{recordFormat, kindWeakerValue, l.Rule, l.File, l.Folder, l.Theirs}
		}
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
