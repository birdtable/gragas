package project

// The record of the lines of a project's own linter files that were weaker
// than a rule when they were set down, of the comments that switched a rule off,
// of the recorded lines gone since, and of the old findings of its tools' reports (.gragas/baseline.jsonl): one
// canonical line of JSON for each, and one for each tool any was written for.

import (
	"bytes"
	"cmp"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// recordFormat is the format of a line of the record, and textFormat that of a
// weaker or gone line with a text, which says the folder the line holds in.
const (
	recordFormat = 1
	textFormat   = 2
)

// NoFolder is the refusal of a weaker or gone line of Tool with a text, written
// before such a line said its folder. Nothing says which folder it was for.
type NoFolder struct {
	*FileError
	Tool string
}

// Unwrap is the refusal of the line, for those that ask for a *FileError.
func (e *NoFolder) Unwrap() error { return e.FileError }

// NoFolderWay is what to do about a NoFolder of tool, which is said.
func NoFolderWay(tool string) string {
	return "take out of the record each line of " + tool + " whose kind is tool or begins with weaker, and type gragas upgrade, which writes them again"
}

// recordName names the record in a refusal.
const recordName = "the record of weaker lines and old findings"

// The kinds of a line of the record: a tool it was written for, a weaker line
// by its text, a weaker value of a config that is code, which has no line, a
// recorded line and a recorded value that are gone from their file, a tool
// whose comments were written, a comment by its text, a tool whose old
// findings were written, and the count of a rule's old findings in a file.
const (
	kindTool        = "tool"
	kindWeaker      = "weaker"
	kindWeakerValue = "weaker-value"
	kindGone        = "weaker-gone"
	kindGoneValue   = "weaker-value-gone"
	kindCommentTool = "comment-tool"
	kindComment     = "comment"
	kindFindingTool = "findings-tool"
	kindFindings    = "findings"
)

// WeakerLine is one weaker line: the Tool whose plugin named it, the rule it
// is weaker than, "" for a setting no rule names, and the file it is in, from the project's root. A line of a
// file is told by its Text, the Folder it holds in and Theirs, the value the
// plugin says, as the text may be the line of the key alone. A value of a config
// that is code has no text, and is told by Folder and Theirs. Theirs is the value as
// canonical JSON. It holds no line number, so a line that moves in its file
// stays the same one.
type WeakerLine struct{ Tool, Rule, File, Text, Folder, Theirs string }

// WeakerRecord is the record: the tools it was written for, whose weaker lines
// it holds, none included, and those lines. A tool it does not name has not
// been written yet. CommentTools and Comments are the same for the comments
// that switch a rule off, each held by its Tool, Rule, File and Text.
// FindingTools are the tools whose old findings were written, and Findings
// those counts, one for a tool, a rule and a file. Gone are the lines and
// values that were recorded and are no longer in their files, each once: they
// excuse nothing, and only leave reads them.
type WeakerRecord struct {
	Tools        []string
	Lines        []WeakerLine
	Gone         []WeakerLine
	CommentTools []string
	Comments     []WeakerLine
	FindingTools []string
	Findings     []model.BaselineRow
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
	Folder string `json:"folder"`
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

// commentRow is the line of a comment as the file holds it.
type commentRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Text   string `json:"text"`
}

// findingRow is the line of a count as the file holds it.
type findingRow struct {
	Format int    `json:"format"`
	Kind   string `json:"kind"`
	Tool   string `json:"tool"`
	Rule   string `json:"rule"`
	File   string `json:"file"`
	Count  int    `json:"count"`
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
	Count  int    `json:"count"`
}

// ParseWeakerRecord reads the record. An empty file names no tool. A tool a
// line names is one the record was written for. Every fault is a *FileError
// naming the file and line; a newer format is a *NewerFile.
func ParseWeakerRecord(file string, data []byte) (WeakerRecord, error) {
	var out WeakerRecord
	n, counted := 0, map[baselineKey]bool{}
	for raw := range bytes.Lines(data) {
		n++
		var row recordRow
		members, err := readFile(file, recordName, textFormat, raw, &row)
		if err != nil {
			return WeakerRecord{}, atLine(err, n)
		}
		c := &faults{file: file, line: n}
		c.oneOf("", "kind", row.Kind, []string{kindTool, kindWeaker, kindWeakerValue, kindGone, kindGoneValue, kindCommentTool, kindComment, kindFindingTool, kindFindings})
		c.str("", "tool", row.Tool)
		l := WeakerLine{Tool: row.Tool, Rule: row.Rule, File: row.File, Theirs: row.Theirs}
		saysFolder := row.Kind == kindWeaker || row.Kind == kindGone
		switch {
		case c.err != nil:
		case saysFolder && row.Format != textFormat:
			c.fail("", "has no folder: %s", NoFolderWay(plainWord(row.Tool).String()))
			refused, _ := errors.AsType[*FileError](c.err)
			return WeakerRecord{}, &NoFolder{FileError: refused, Tool: row.Tool}
		case saysFolder:
			if _, said := members["folder"]; !said {
				c.fail("", "has no folder: write the folder the line holds in, \"\" for the project's own")
			}
		case row.Format != recordFormat:
			c.fail("", "format %d is that of a weaker line with a text: write \"format\":%d", row.Format, recordFormat)
		}
		switch row.Kind {
		case kindWeaker, kindGone, kindComment:
			l.Text = row.Text
			c.str("", "text", row.Text)
		}
		if saysFolder || row.Kind == kindWeakerValue || row.Kind == kindGoneValue {
			l.Folder = row.Folder
			if row.Folder != "" {
				c.path("", "folder", row.Folder)
			}
		}
		if row.Kind != kindTool && row.Kind != kindCommentTool && row.Kind != kindFindingTool {
			// a weaker line, and a gone one, may be of no rule
			if row.Kind == kindComment || row.Kind == kindFindings {
				c.str("", "rule", row.Rule)
			}
			c.path("", "file", row.File)
		}
		switch row.Kind {
		case kindWeaker, kindWeakerValue:
			c.str("", "theirs", row.Theirs)
			out.Lines = append(out.Lines, l)
			out.Tools = append(out.Tools, row.Tool)
		case kindGone, kindGoneValue:
			c.str("", "theirs", row.Theirs)
			out.Gone = append(out.Gone, l)
			out.Tools = append(out.Tools, row.Tool)
		case kindTool:
			out.Tools = append(out.Tools, row.Tool)
		case kindComment:
			l.Theirs = ""
			out.Comments = append(out.Comments, l)
		case kindCommentTool:
			out.CommentTools = append(out.CommentTools, row.Tool)
		case kindFindingTool:
			out.FindingTools = append(out.FindingTools, row.Tool)
		case kindFindings:
			out.Findings = append(out.Findings, countedRow(c, row, counted))
			out.FindingTools = append(out.FindingTools, row.Tool)
		}
		if c.err != nil {
			return WeakerRecord{}, c.err
		}
	}
	slices.Sort(out.Tools)
	out.Tools = slices.Compact(out.Tools)
	slices.Sort(out.CommentTools)
	out.CommentTools = slices.Compact(out.CommentTools)
	slices.Sort(out.FindingTools)
	out.FindingTools = slices.Compact(out.FindingTools)
	return out, nil
}

// RenderWeakerRecord is the bytes of r: its tools by name, those of its lines
// among them, and then its lines by tool, file, rule, text, folder and value,
// then the gone ones in that order, each once, then the same for its comments, a comment's line marking no tool, and then
// for its counts, by tool, rule and file.
func RenderWeakerRecord(r WeakerRecord) ([]byte, error) {
	lines, comments := slices.SortedFunc(slices.Values(r.Lines), weakerOrder), slices.SortedFunc(slices.Values(r.Comments), weakerOrder)
	gone := EachOnce(r.Gone)
	tools := slices.Clone(r.Tools)
	for _, l := range slices.Concat(lines, gone) {
		tools = append(tools, l.Tool)
	}
	slices.Sort(tools)
	var rows []any
	for _, tool := range slices.Compact(tools) {
		rows = append(rows, toolRow{recordFormat, kindTool, tool})
	}
	rows = append(rows, weakerRows(lines, kindWeaker, kindWeakerValue)...)
	rows = append(rows, weakerRows(gone, kindGone, kindGoneValue)...)
	marked := slices.Sorted(slices.Values(r.CommentTools))
	for _, tool := range slices.Compact(marked) {
		rows = append(rows, toolRow{recordFormat, kindCommentTool, tool})
	}
	for _, l := range comments {
		rows = append(rows, commentRow{recordFormat, kindComment, l.Tool, l.Rule, l.File, l.Text})
	}
	rows = append(rows, findingRows(r)...)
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

// weakerOrder is the order the record holds its weaker lines in.
func weakerOrder(a, b WeakerLine) int {
	return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.File, b.File), cmp.Compare(a.Rule, b.Rule),
		cmp.Compare(a.Text, b.Text), cmp.Compare(a.Folder, b.Folder), cmp.Compare(a.Theirs, b.Theirs))
}

// EachOnce is lines in the record's order, each held once, as the record holds
// the lines that are gone.
func EachOnce(lines []WeakerLine) []WeakerLine {
	return slices.Compact(slices.SortedFunc(slices.Values(lines), weakerOrder))
}

// weakerRows are the lines of lines as the file holds them: one with a text of
// the kind text, and a value, which has none, of the kind value.
func weakerRows(lines []WeakerLine, text, value string) []any {
	rows := make([]any, 0, len(lines))
	for _, l := range lines {
		if l.Text == "" {
			rows = append(rows, valueRow{recordFormat, value, l.Tool, l.Rule, l.File, l.Folder, l.Theirs})
			continue
		}
		rows = append(rows, textRow{textFormat, text, l.Tool, l.Rule, l.File, l.Folder, l.Text, l.Theirs})
	}
	return rows
}

// countedRow is the count row holds, each tool, rule and file once in counted.
func countedRow(c *faults, row recordRow, counted map[baselineKey]bool) model.BaselineRow {
	found := model.BaselineRow{Count: row.Count, Path: row.File, Rule: row.Rule, Tool: row.Tool}
	if row.Count < 1 {
		c.fail("", "count must be a whole number, 1 or more: take the line out where there are none")
	}
	if counted[keyOf(found)] {
		c.fail("", "the tool, rule and file of this line are written twice")
	}
	counted[keyOf(found)] = true
	return found
}

// findingRows are the lines of r's counts, after those of their tools.
func findingRows(r WeakerRecord) []any {
	counts := slices.SortedFunc(slices.Values(r.Findings), byBaselineKey)
	tools := slices.Clone(r.FindingTools)
	for _, f := range counts {
		tools = append(tools, f.Tool)
	}
	slices.Sort(tools)
	var rows []any
	for _, tool := range slices.Compact(tools) {
		rows = append(rows, toolRow{recordFormat, kindFindingTool, tool})
	}
	for _, f := range counts {
		rows = append(rows, findingRow{recordFormat, kindFindings, f.Tool, f.Rule, f.Path, f.Count})
	}
	return rows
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
