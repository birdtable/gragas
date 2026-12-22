package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

var (
	// checkFrom is the first table a check's query reads, the one its rows are of.
	checkFrom = regexp.MustCompile(`\bFROM\s+"?([a-z_]+)`)
	// checkSelect is what a check's query selects.
	checkSelect = regexp.MustCompile(`^SELECT\s+(?:DISTINCT\s+)?(.+?)\s+FROM\b`)
)

// checkRows is the table the rows of a check's query are of and the column each
// cell of a row is, "" and nil when the query is not of that shape.
func checkRows(query string) (string, []string) {
	from, list := checkFrom.FindStringSubmatch(query), checkSelect.FindStringSubmatch(query)
	if from == nil || list == nil {
		return "", nil
	}
	var columns []string
	for cell := range strings.SplitSeq(list[1], ",") {
		cell = strings.TrimSpace(cell)
		columns = append(columns, strings.Trim(cell[strings.LastIndex(cell, ".")+1:], `"`))
	}
	return from[1], columns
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
	cells, _ := v.(map[string]any)
	return cells
}

// lineOfRow is the number of the first line of data that holds row, whose cells
// are the columns given, 0 for none. A column a line does not write is not
// compared, and a row with no column of the line's is on no line.
func lineOfRow(data []byte, columns, row []string) int {
	for i, line := range fileLines(data) {
		cells, seen, holds := lineCells(line), 0, true
		for n, column := range columns {
			value, ok := cells[column]
			if !ok || n >= len(row) {
				continue
			}
			seen++
			// The store quotes each cell it holds.
			holds = holds && strconv.Quote(fmt.Sprint(value)) == row[n]
		}
		if seen > 0 && holds {
			return i + 1
		}
	}
	return 0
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
// check found is one, on the line that holds it. Any other refusal, and a row
// that is found on no line, is one finding in the store's words.
func refusedTables(dir string, files []model.StoreFile, checks []port.TableCheck, refusal error) []model.Finding {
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
			line := lineOfRow(data[name], columns, row)
			if line == 0 {
				return whole
			}
			out = append(out, tableFinding(dir, name, line, fmt.Sprintf("the check %q found this row: %s", b.Check, strings.Join(row, " ")), ""))
		}
		if b.More > 0 {
			out = append(out, tableFinding(dir, name, 0, fmt.Sprintf("the check %q found %d more rows", b.Check, b.More), ""))
		}
	}
	return out
}

// writtenTables are what validate says of the table files as they are written,
// which no load refuses: a line that is not in its canonical form, and a path
// pattern gragas cannot match.
func writtenTables(dir string, files []model.StoreFile) []model.Finding {
	matchers := contract.TableFiles()["tag_matchers"]
	var out []model.Finding
	for _, f := range files {
		for i, line := range fileLines(f.Data) {
			if handEdited(line) {
				out = append(out, tableFinding(dir, f.Name, i+1, "the line was edited by hand: it is not in its canonical form",
					"write its members in order, with no space between them and a newline at its end"))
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
	kind, _ := cells["matcher_kind"].(string)
	evidence := project.Evidence(kind)
	if evidence != project.EvidencePath && evidence != project.EvidenceFilePresent {
		return nil
	}
	tag, _ := cells["tag_id"].(string)
	pattern, _ := cells["pattern"].(string)
	if _, err := project.NewMatchers([]project.Matcher{{Tag: tag, Evidence: evidence, Pattern: pattern}}); err != nil {
		return fmt.Errorf("the pattern %q of tag %s cannot be matched: %w", pattern, tag, err)
	}
	return nil
}
