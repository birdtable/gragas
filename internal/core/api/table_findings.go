package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// checkRows is the table the rows of a check's query are of, the first it reads
// from, and the column each cell of a row is, "" and nil when the query is not
// of that shape.
func checkRows(query string) (string, []string) {
	rest, ok := strings.CutPrefix(strings.Join(strings.Fields(query), " "), "SELECT ")
	list, after, found := strings.Cut(strings.TrimPrefix(rest, "DISTINCT "), " FROM ")
	if !ok || !found {
		return "", nil
	}
	// A query over a list reads it from a subquery of the list's own table.
	for strings.HasPrefix(after, "(") {
		_, after, _ = strings.Cut(after, " FROM ")
	}
	table := strings.TrimPrefix(after, `"`)
	if end := strings.IndexFunc(table, func(r rune) bool { return r != '_' && (r < 'a' || r > 'z') }); end >= 0 {
		table = table[:end]
	}
	var columns []string
	for cell := range strings.SplitSeq(list, ",") {
		cell = strings.TrimSpace(cell)
		columns = append(columns, strings.Trim(cell[strings.LastIndex(cell, ".")+1:], `"`))
	}
	return table, columns
}

// fileLines is each line of a table file with its end, none for an empty file.
func fileLines(data []byte) [][]byte {
	lines := bytes.SplitAfter(data, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// lineCells is a line of a table file by column, nil when it is no object.
func lineCells(line []byte) map[string]any {
	v, err := jsonValue(string(line))
	if err != nil {
		return nil
	}
	if cells, ok := v.(map[string]any); ok {
		return cells
	}
	return nil
}

// cellText is the text of a column of a line, "" when it holds none.
func cellText(cells map[string]any, column string) string {
	if text, ok := cells[column].(string); ok {
		return text
	}
	return ""
}

// nullUnwritten are the columns of a table that hold NULL where a line does
// not write them: those with no default.
func nullUnwritten(table string) map[string]bool {
	out := map[string]bool{}
	for _, t := range contract.Tables() {
		if t.Name != table {
			continue
		}
		for _, c := range t.Columns {
			out[c.Name] = c.Default == nil
		}
	}
	return out
}

// lineOfRow is the number of the first line of data that holds row, whose cells
// are the columns given, 0 for none. A column of null that a line does not
// write is NULL there, any other the line does not write is not compared, and a
// row with no column the line writes is on no line.
func lineOfRow(data []byte, null map[string]bool, columns, row []string) int {
	for i, line := range fileLines(data) {
		cells, seen, holds := lineCells(line), 0, true
		for n, column := range columns {
			value, ok := cells[column]
			switch {
			case n >= len(row):
			case ok && value != nil:
				seen++
				// The store quotes each cell it holds.
				holds = holds && strconv.Quote(fmt.Sprint(value)) == row[n]
			case ok || null[column]:
				holds = holds && row[n] == "NULL"
			}
		}
		if seen > 0 && holds {
			return i + 1
		}
	}
	return 0
}

// refusalText is each finding of a refused load with its file and line, for an
// error that must say them all.
func refusalText(findings []model.Finding) string {
	each := make([]string, len(findings))
	for i, f := range findings {
		each[i] = f.Msg
		if f.File != "" {
			each[i] = f.Entity + ": " + f.Msg
		}
	}
	return strings.Join(each, "; ")
}

// tableFinding is a finding on a line of the table file name in dir, line 0 for
// the whole file.
func tableFinding(dir, name string, line int, msg, fix string) model.Finding {
	file := path.Join(dir, name)
	at := file
	if line > 0 {
		at = fmt.Sprintf("%s:%d", file, line)
	}
	return model.Finding{Entity: at, Msg: msg, Fix: fix, File: file, Line: line}
}

// refusedTables are the findings of a rulebook the store refused. Each row a
// check found is one, on the line that holds it: of its table's file, or, for a
// table filled from the rule files, of its rule's (sites). Any other refusal,
// and a row that is found on no line, is one finding in the store's words.
func refusedTables(dir string, files []model.StoreFile, sites map[string]format.Site, checks []port.TableCheck, refusal error) []model.Finding {
	words := refusal.Error()
	if dir != "" {
		words = dir + ": " + words
	}
	whole := []model.Finding{{Entity: TablesEntity, Msg: words}}
	broken, ok := errors.AsType[*model.BrokenChecks](refusal)
	if !ok {
		return whole
	}
	data := map[string][]byte{}
	for _, f := range files {
		data[f.Name] = f.Data
	}
	queries := map[string]string{}
	for _, c := range checks {
		queries[c.Name] = c.Query
	}
	var out []model.Finding
	for _, b := range broken.Checks {
		table, columns := checkRows(queries[b.Check])
		name := contract.TableFiles()[table]
		for _, row := range b.Rows {
			at := format.Site{File: path.Join(dir, name), Line: lineOfRow(data[name], nullUnwritten(table), columns, row)}
			if data[name] == nil {
				at = sites["rule:"+ruleOfRow(columns, row)]
			}
			if at.Line == 0 {
				return whole
			}
			out = append(out, tableFinding("", at.File, at.Line, fmt.Sprintf("the check %q found this row: %s", b.Check, model.ShownRow(row)), ""))
		}
		if b.More > 0 && data[name] == nil {
			// no table file holds these rows: the rulebook's folder is what is said
			out = append(out, model.Finding{Entity: TablesEntity, File: dir, Msg: fmt.Sprintf("the check %q found %d more rows", b.Check, b.More)})
		} else if b.More > 0 {
			out = append(out, tableFinding(dir, name, 0, fmt.Sprintf("the check %q found %d more rows", b.Check, b.More), ""))
		}
	}
	return out
}

// ruleOfRow is the rule a row of a check is of, "" when no column says one.
func ruleOfRow(columns, row []string) string {
	i := slices.Index(columns, "rule_id")
	if i < 0 || i >= len(row) {
		return ""
	}
	id, err := strconv.Unquote(row[i])
	if err != nil {
		return ""
	}
	return id
}

// writtenTables are what validate says of the table files as they are written,
// which no load refuses: a line that is not in its canonical form, and a path
// pattern gragas cannot match.
func writtenTables(dir string, files []model.StoreFile) []model.Finding {
	matchers := contract.TableFiles()["tag_matchers"]
	var out []model.Finding
	for _, f := range files {
		for i, line := range fileLines(f.Data) {
			if _, edited := lineForm(f.Name, line); edited {
				fix := "write its members in order, with no space between them and a newline at its end"
				if format.RuleFile("", f.Name) {
					fix = "write its members in the order gragas writes a rule's, with no space between them and a newline at its end"
				}
				out = append(out, tableFinding(dir, f.Name, i+1, "the line was edited by hand: it is not in its canonical form", fix))
			}
			if f.Name != matchers {
				continue
			}
			if err := matchable(lineCells(line)); err != nil {
				out = append(out, tableFinding(dir, f.Name, i+1, err.Error(), "write a pattern gragas can match"))
			}
		}
	}
	return out
}

// handEdited is whether line is a JSON object written in another form than the
// canonical one.
func handEdited(line []byte) bool {
	var row map[string]json.RawMessage
	err := jsonl.NewReader(bytes.NewReader(line), jsonl.Canonical(), jsonl.MaxLine(format.MaxTableFile)).Next(&row)
	return errors.Is(err, jsonl.ErrNotCanonical)
}

// matchable is why gragas cannot match the path pattern of a tag_matchers row,
// nil for a row it can and for a matcher of another kind.
func matchable(cells map[string]any) error {
	evidence := project.Evidence(cellText(cells, "matcher_kind"))
	if evidence != project.EvidencePath && evidence != project.EvidenceFilePresent {
		return nil
	}
	tag, pattern := cellText(cells, "tag_id"), cellText(cells, "pattern")
	if _, err := project.NewMatchers([]project.Matcher{{Tag: tag, Evidence: evidence, Pattern: pattern}}); err != nil {
		return fmt.Errorf("the pattern %q of tag %s cannot be matched: %w", pattern, tag, err)
	}
	return nil
}
