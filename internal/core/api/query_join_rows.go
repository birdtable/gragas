package coreapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
)

// pathsApart refuses the i-th rulebook where it and an earlier one give a tag
// that is one in every rulebook by other paths: their patterns would be summed,
// and a rule of either would reach the files of the other's.
func pathsApart(books []namedTables, read []map[string][]tableRow, i int) error {
	mine := sharedPaths(read[i])
	for k := range i {
		theirs := sharedPaths(read[k])
		for _, id := range slices.Sorted(maps.Keys(mine)) {
			if other, ok := theirs[id]; ok && other != mine[id] {
				return &queryNotReady{msg: fmt.Sprintf("the rulebooks %s and %s give the tag %s by other paths, and a tag of its dimension is one in every rulebook: pin one of the two", books[k].name, books[i].name, id)}
			}
		}
	}
	return nil
}

// scopeContents are each scope with the tags it takes and leaves.
func scopeContents(t map[string][]tableRow) map[string]string {
	tags := map[string][]string{}
	for _, row := range t["scope_tags.jsonl"] {
		tags[text(row["scope_id"])] = append(tags[text(row["scope_id"])], canonical(row))
	}
	out := contentsBy(t["scopes.jsonl"], "scope_id")
	for id := range out {
		slices.Sort(tags[id])
		out[id] += strings.Join(tags[id], "")
	}
	return out
}

// guideContents are each part's guide: its row of the rulebook's file and its text.
func guideContents(t map[string][]tableRow) map[string]string {
	out := map[string]string{}
	for _, row := range t[format.RulebookRowFile] {
		// the store refuses what is no list, so a failure here leaves none
		guides, err := objects(row, "guides")
		if err != nil {
			continue
		}
		for _, g := range guides {
			out[text(g["part"])] = canonical(g)
		}
	}
	for _, row := range t[guideRowsFile] {
		out[text(row["part"])] += canonical(row)
	}
	return out
}

// apply writes one later rulebook's rows with the ids of the joined tables.
func (r renames) apply(tables map[string][]tableRow) error {
	for file, rows := range tables {
		for _, row := range rows {
			if err := r.row(file, row); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r renames) row(file string, row tableRow) error {
	switch file {
	case format.RuleLinesFile:
		return r.line(row)
	case format.RulebookRowFile:
		var lost error
		err := eachOf(row, "guides", func(g tableRow) {
			rename(g, "part", r.documents)
			rename(g, "source_id", r.sources)
			lost = errors.Join(lost, renameList(g, "tags", func(id string) string { return to(r.tags, id) }))
		})
		return errors.Join(err, lost)
	case guideRowsFile:
		rename(row, "part", r.documents)
		return nil
	}
	for column, ids := range map[string]map[string]string{
		"rule_id": r.rules, "related_rule_id": r.rules, "replaced_by_rule_id": r.rules, "tightens": r.rules,
		"source_id": r.sources, "decision_id": r.decisions, "decision": r.decisions, "term_id": r.terms,
		"supersedes": r.decisions, "superseded_by": r.decisions,
		"scope_id": r.scopes, "document_id": r.documents,
		"tag_id": r.tags, "related_tag_id": r.tags,
	} {
		rename(row, column, ids)
	}
	switch file {
	case "tags.jsonl":
		// a renamed tag's siblings are its own rulebook's, so its position
		// among them is not one among the first's
		if strings.Contains(text(row["tag_id"]), ":") {
			delete(row, "position")
		}
	case "sources.jsonl":
		r.locator(row)
	case "decisions.jsonl":
		return r.cited(row)
	}
	return nil
}

// cited renames what a decision rests on.
func (r renames) cited(row tableRow) error {
	if err := renameList(row, "cited_rules", func(id string) string { return to(r.rules, id) }); err != nil {
		return err
	}
	if err := renameList(row, "cited_sources", func(id string) string { return to(r.sources, id) }); err != nil {
		return err
	}
	// a cited binding is written <rule id> <tool> <key>
	return renameList(row, "cited_bindings", func(cited string) string {
		id, rest, _ := strings.Cut(cited, " ")
		return to(r.rules, id) + " " + rest
	})
}

// rename writes the value of column as ids says. A row, or an item of a list in
// one, that has no such column is left as it is: it may be null.
func rename(row tableRow, column string, ids map[string]string) {
	if out, ok := ids[text(row[column])]; ok && row[column] != nil {
		row[column] = jsonString(out)
	}
}

// encoded is v as a value of a row.
func encoded(v any) (json.RawMessage, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("write a row: %w", err)
	}
	return data, nil
}

// given says whether the row holds a value in column.
func given(row tableRow, column string) bool {
	return row[column] != nil && string(row[column]) != "null"
}

func renameList(row tableRow, column string, renamed func(string) string) error {
	if !given(row, column) {
		return nil
	}
	var list []string
	if err := json.Unmarshal(row[column], &list); err != nil {
		return fmt.Errorf("%s is no list of ids: %w", column, err)
	}
	for i, id := range list {
		list[i] = renamed(id)
	}
	data, err := encoded(list)
	row[column] = data
	return err
}

// locator renames the decision a source of the rulebook's own stands on.
func (r renames) locator(row tableRow) {
	if text(row["kind"]) != "own-decision" {
		return
	}
	id, prefixed := strings.CutPrefix(text(row["locator"]), "decision:")
	if out, ok := r.decisions[id]; ok {
		if prefixed {
			out = "decision:" + out
		}
		row["locator"] = jsonString(out)
	}
}

// objects are the items of the list in column.
func objects(row tableRow, column string) ([]tableRow, error) {
	if !given(row, column) {
		return nil, nil
	}
	var list []tableRow
	if err := json.Unmarshal(row[column], &list); err != nil {
		return nil, fmt.Errorf("%s is no list of objects: %w", column, err)
	}
	return list, nil
}

// eachOf changes each object of the list in column.
func eachOf(row tableRow, column string, change func(tableRow)) error {
	list, err := objects(row, column)
	if err != nil || list == nil {
		return err
	}
	for _, item := range list {
		change(item)
	}
	data, err := encoded(list)
	row[column] = data
	return err
}

// line renames the ids of one rule's line.
func (r renames) line(row tableRow) error {
	rename(row, "id", r.rules)
	rename(row, "replaced_by", r.rules)
	if err := renameList(row, "aliases", func(id string) string { return to(r.rules, id) }); err != nil {
		return err
	}
	if err := renameList(row, "tags", func(id string) string { return to(r.tags, id) }); err != nil {
		return err
	}
	if err := renameList(row, "scopes", func(id string) string { return to(r.scopes, id) }); err != nil {
		return err
	}
	for column, change := range map[string]func(tableRow){
		"sources":    func(t tableRow) { rename(t, "ref", r.sources) },
		"exemptions": func(t tableRow) { rename(t, "scope", r.scopes) },
		"bindings":   func(t tableRow) { rename(t, "tightens", r.rules) },
	} {
		if err := eachOf(row, column, change); err != nil {
			return err
		}
	}
	if err := inObject(row, "reasoning", func(in tableRow) error {
		rename(in, "decision", r.decisions)
		return nil
	}); err != nil {
		return err
	}
	return inObject(row, "relations", func(in tableRow) error {
		for relation := range in {
			if err := renameList(in, relation, func(id string) string { return to(r.rules, id) }); err != nil {
				return err
			}
		}
		return nil
	})
}

// inObject changes the object in column.
func inObject(row tableRow, column string, change func(tableRow) error) error {
	if !given(row, column) {
		return nil
	}
	var in tableRow
	if err := json.Unmarshal(row[column], &in); err != nil {
		return fmt.Errorf("%s of %s is no object: %w", column, text(row["id"]), err)
	}
	if err := change(in); err != nil {
		return err
	}
	data, err := encoded(in)
	row[column] = data
	return err
}

// joining is the joined tables as they grow.
type joining struct {
	books []namedTables
	keys  map[string][]string
	out   map[string][]tableRow
	// held is the row under each file and key, and the rulebook it came from.
	held map[string]heldRow
	said map[string]bool
	rows []tableRow
}

type heldRow struct {
	book int
	row  tableRow
}

// say adds one row of row_rulebooks, once.
func (j *joining) say(table, id, rulebook string, content any) {
	key := table + "\x00" + id + "\x00" + rulebook
	if j.said[key] {
		return
	}
	j.said[key] = true
	row := tableRow{"table_name": jsonString(table), "row_id": jsonString(id), "rulebook": jsonString(rulebook)}
	if content != nil {
		row["content"] = json.RawMessage(canonical(content))
	}
	j.rows = append(j.rows, row)
}
