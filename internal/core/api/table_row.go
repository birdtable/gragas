package coreapi

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// readTableRows holds each row a load hands the store to the columns its table
// declares: the store drops a key no column takes and keeps one of two, without
// a word. A rule file's line is readRuleLines' to read, and rulebook.json's one
// row is not held here. A row is named by its file and its line there. No key
// the file made up is quoted: it can be anyone's name.
func readTableRows(tables []contract.Table, files []model.StoreFile) error {
	for _, f := range files {
		i := slices.IndexFunc(tables, func(t contract.Table) bool { return t.Name+".jsonl" == f.Name })
		if i < 0 || f.Name == format.RuleLinesFile || f.Name == format.RulebookRowFile {
			continue
		}
		columns := make([]string, len(tables[i].Columns))
		for j, c := range tables[i].Columns {
			columns[j] = c.Name
		}
		n := 0
		for line := range bytes.SplitSeq(f.Data, []byte("\n")) {
			n++
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			if err := readTableRow(line, columns); err != nil {
				file, at := f.Place(n)
				return fmt.Errorf("%w: row %d of %s: %w", port.ErrRulebookRefused, at, file, err)
			}
		}
	}
	return nil
}

// readTableRow refuses a line that does not read as one object, a key named
// twice at any depth, and a key that is none of columns.
func readTableRow(line []byte, columns []string) error {
	v, err := canon.Decode(line)
	if err != nil {
		// canon's detail can quote a key of the file, so it is not said
		if ce, ok := errors.AsType[*canon.Error](err); ok {
			err = &canon.Error{Kind: ce.Kind, Offset: ce.Offset}
		}
		return fmt.Errorf("it is not read: %w", err)
	}
	row, ok := v.(canon.Object)
	if !ok {
		return errors.New("it is no JSON object")
	}
	for _, key := range slices.Sorted(maps.Keys(row)) {
		if slices.Contains(columns, key) {
			continue
		}
		if i := slices.IndexFunc(columns, func(c string) bool { return strings.EqualFold(c, key) }); i >= 0 {
			return fmt.Errorf("it holds %s in another letter case", columns[i])
		}
		return fmt.Errorf("it holds a key no column takes: its keys are %s", strings.Join(columns, ", "))
	}
	return nil
}
