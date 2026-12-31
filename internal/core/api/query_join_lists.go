package coreapi

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// clash records both sides of a key two rulebooks hold with two contents.
func (j *joining) clash(table, id string, first heldRow, book int, row tableRow) {
	j.say(table, id, j.books[first.book].name, first.row)
	j.say(table, id, j.books[book].name, row)
}

// add takes the i-th rulebook's rows.
func (j *joining) add(i int, tables map[string][]tableRow, r renames) error {
	if err := j.numberOn(tables["rule_history.jsonl"]); err != nil {
		return err
	}
	for _, file := range slices.Sorted(maps.Keys(tables)) {
		for _, row := range tables[file] {
			if file == format.RulebookRowFile {
				if err := j.rulebookRow(i, row); err != nil {
					return err
				}
				continue
			}
			id := text(row["rule_id"])
			if file == format.RuleLinesFile {
				id = text(row["id"])
			}
			if !r.shared[id] {
				j.put(i, file, row)
			}
		}
	}
	return nil
}

// numberOn numbers a rulebook's history on from the rows already joined.
func (j *joining) numberOn(history []tableRow) error {
	last := 0
	for _, row := range j.out["rule_history.jsonl"] {
		n, err := strconv.Atoi(string(row["number"]))
		if err != nil {
			return fmt.Errorf("a row of the history has no number: %w", err)
		}
		last = max(last, n)
	}
	for _, row := range history {
		n, err := strconv.Atoi(string(row["number"]))
		if err != nil {
			return fmt.Errorf("a row of the history has no number: %w", err)
		}
		row["number"] = json.RawMessage(strconv.Itoa(last + n))
	}
	return nil
}

// keyOf is the key of a row of file, its values parted by a space. A table with
// none is keyed by the whole row.
func (j *joining) keyOf(file string, row tableRow) string {
	key := j.keys[file]
	switch file {
	case "tag_matchers.jsonl":
		// the store numbers them, and two rulebooks number theirs alike
		delete(row, "matcher_id")
		key = nil
	case guideRowsFile:
		key = []string{"part"}
	}
	if key == nil {
		return canonical(row)
	}
	parts := make([]string, len(key))
	for i, c := range key {
		parts[i] = strings.Trim(string(row[c]), `"`)
	}
	return strings.Join(parts, " ")
}

// put takes one row. A row of a key not seen stands as it is; one that says
// what the held row says is that row; any other is recorded with the rulebook
// of each side, and the earlier one's row stands in the table.
func (j *joining) put(i int, file string, row tableRow) {
	key := j.keyOf(file, row)
	at := file + "\x00" + key
	first, ok := j.held[at]
	switch {
	case !ok:
		j.held[at] = heldRow{book: i, row: row}
		j.out[file] = append(j.out[file], row)
	case first.book == i:
		// the rulebook's own two rows: the store says what is wrong with them
		j.out[file] = append(j.out[file], row)
	case canonical(first.row) != canonical(row):
		j.clash(strings.TrimSuffix(file, ".jsonl"), key, first, i, row)
	}
}

// listKey is a list of the rulebook's row that one of its tables is filled
// from, and the field that keys each item.
//
// The base a rulebook is built on, and the layers below it, are no such list:
// rulebook_base and rulebook_bases are the first rulebook's alone, both of
// them, and what a later one says of its own is in row_rulebooks, in its whole
// row.
type listKey struct{ column, table, key string }

func listKeys() []listKey {
	return []listKey{
		{"owners", "rulebook_owners", "owner_id"},
		{"tested_tools", "tested_tools", "tool_id"},
		{"tested_plugins", "tested_plugins", "name"},
		{"tested_adapters", "tested_adapters", "name"},
		{"guides", "documents", "part"},
		{"checker_modules", "checkers", "checker"},
	}
}

// rulebookRow joins the one row of a rulebook's file into the first one's: its
// lists item by item, and the rest of it the first's, each other one recorded.
func (j *joining) rulebookRow(i int, row tableRow) error {
	file := format.RulebookRowFile
	if len(j.out[file]) == 0 {
		j.out[file] = []tableRow{maps.Clone(row)}
		j.held[file] = heldRow{book: i, row: row}
	}
	into, first := j.out[file][0], j.held[file]
	if first.book != i {
		j.say("rulebook", j.books[first.book].name, j.books[first.book].name, first.row)
		j.say("rulebook", j.books[i].name, j.books[i].name, row)
	}
	smallerLimit(into, row, "agents_max_file_bytes")
	for _, l := range listKeys() {
		if err := j.list(i, l, row, into); err != nil {
			return err
		}
	}
	return nil
}

// smallerLimit writes into into the limit of column that row sets, where it is
// the smaller of the two or into sets none: the smaller holds, as in link.Join.
func smallerLimit(into, row tableRow, column string) {
	limit := func(r tableRow) int {
		n, err := strconv.Atoi(string(r[column]))
		if err != nil {
			return 0
		}
		return n
	}
	if n, had := limit(row), limit(into); n > 0 && (had == 0 || n < had) {
		into[column] = row[column]
	}
}

// list adds to the list of into the items of row's that no earlier rulebook
// holds.
func (j *joining) list(i int, l listKey, row, into tableRow) error {
	items, err := objects(row, l.column)
	if err != nil {
		return err
	}
	all, err := objects(into, l.column)
	if err != nil {
		return err
	}
	first := j.held[format.RulebookRowFile].book == i
	for _, item := range items {
		id := text(item[l.key])
		at := format.RulebookRowFile + "\x00" + l.column + "\x00" + id
		had, ok := j.held[at]
		switch {
		case !ok:
			j.held[at] = heldRow{book: i, row: item}
			if !first {
				all = append(all, item)
			}
		case had.book != i && canonical(had.row) != canonical(item):
			j.clash(l.table, id, had, i, item)
		}
	}
	if first || all == nil {
		return nil
	}
	data, err := encoded(all)
	into[l.column] = data
	return err
}

// files are the joined rows as the store reads them.
func (j *joining) files() ([]model.StoreFile, error) {
	if len(j.rows) > 0 {
		j.out[rowRulebooksTable+".jsonl"] = j.rows
	}
	var out []model.StoreFile
	for _, name := range slices.Sorted(maps.Keys(j.out)) {
		var data []byte
		for _, row := range j.out[name] {
			line, err := encoded(row)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			data = append(append(data, line...), '\n')
		}
		out = append(out, model.StoreFile{Name: name, Data: data})
	}
	return out, nil
}
