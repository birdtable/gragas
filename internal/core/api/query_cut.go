package coreapi

// In a join, a private rulebook's tables are cut before they are joined, where
// the project is not marked private: the agent files are written from the
// joined tables, and the public rulebooks' are written as always. What passes
// is named here, column by column; a table or a column not named is left out.
// The cut gives nothing Shown does not give: a private rule stands by its id,
// with the places it applies in.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// cutColumns are the columns that pass of each table of a cut rulebook, by its
// table file. A column that may not be empty, and would hold a text, holds
// model.HeldText instead (heldColumns).
func cutColumns() map[string][]string {
	return map[string][]string{
		format.RuleLinesFile: {"id", "strength", "status", "origin", "scopes", "tags", "files"},
		"scopes.jsonl":       {"scope_id"},
		"scope_tags.jsonl":   {"scope_id", "tag_id", "is_excluded"},
		"tags.jsonl":         {"tag_id", "dimension_id", "position"},
		"tag_relations.jsonl": {
			"tag_id", "relation", "related_tag_id",
		},
		"tag_matchers.jsonl": {"matcher_id", "tag_id", "matcher_kind", "pattern", "name"},
		"dimensions.jsonl":   {"dimension_id", "when_missing"},
		// the rulebook's own settings: no list of it that a person writes
		// words into
		format.RulebookRowFile: {
			"rule_file_dimensions", "contract", "language", "kind", "name", "version", "min_engine",
			"docs_url", "explorer_url", "docs_profile", "statement_words", "reasoning_words", "contribution",
			"checker_second_reviewer", "checker_proof", "decision_required", "trial_releases", "review_days",
			"presets_in_tree", "private", "agents_max_file_bytes", "review_max_file_bytes", "require",
			"licence_rules", "licence_checker_code", "licence_presets",
			"owners", "base", "bases", "tested_tools", "tested_plugins", "tested_adapters",
		},
	}
}

// heldColumns are the columns a load takes no empty value of.
func heldColumns() map[string]string {
	return map[string]string{
		format.RuleLinesFile: "statement",
		"scopes.jsonl":       "description",
		"tags.jsonl":         "description",
		"dimensions.jsonl":   "description",
	}
}

// cutPrivate cuts the tables of each of books that is marked to be. rules are
// the joined book's as shown: the held ones are no public rulebook's, and only
// they pass of a cut one, since a rule a public rulebook holds too is written
// from that one's tables.
func cutPrivate(books []namedTables, rules []model.Rule) error {
	held := map[string]bool{}
	for _, r := range rules {
		if r.Held {
			held[string(r.ID)] = true
		}
	}
	read, err := readBooks(books)
	if err != nil {
		return err
	}
	for i := range books {
		b := &books[i]
		if !b.cut {
			continue
		}
		names := renames{rules: map[string]string{}, shared: map[string]bool{}}
		names.ruleNames(b.name, rules)
		passed := map[string]bool{}
		for own, joined := range names.rules {
			passed[own] = held[joined]
		}
		cut := cutRows(read[i], passed)
		for k, other := range books {
			if !other.cut {
				leaveToPublic(cut, read[k])
			}
		}
		if b.files, err = tableData(cut); err != nil {
			return fmt.Errorf("the tables of the rulebook %s: %w", b.name, err)
		}
	}
	return nil
}

// readBooks are the rows of each rulebook's table files.
func readBooks(books []namedTables) ([]map[string][]tableRow, error) {
	read := make([]map[string][]tableRow, len(books))
	for i, b := range books {
		read[i] = map[string][]tableRow{}
		for _, f := range b.files {
			rows, err := rowsIn(f)
			if err != nil {
				return nil, fmt.Errorf("%s of the rulebook %s: %w", f.Name, b.name, err)
			}
			read[i][f.Name] = rows
		}
	}
	return read, nil
}

// tableData are tables as table files, one with no row left out.
func tableData(tables map[string][]tableRow) ([]model.StoreFile, error) {
	files := make([]model.StoreFile, 0, len(tables))
	for _, name := range slices.Sorted(maps.Keys(tables)) {
		var data []byte
		for _, row := range tables[name] {
			line, err := encoded(row)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			data = append(append(data, line...), '\n')
		}
		if len(data) > 0 {
			files = append(files, model.StoreFile{Name: name, Data: data})
		}
	}
	return files, nil
}

// cutRows are the rows that pass of tables: the rules passed, the scopes and
// tags those stand on, and the rulebook's settings.
func cutRows(tables map[string][]tableRow, passed map[string]bool) map[string][]tableRow {
	c := cutting{tables: tables, out: map[string][]tableRow{}}
	scopes, tags := map[string]bool{}, map[string]bool{}
	c.keep(format.RuleLinesFile, func(row tableRow) bool {
		if !passed[text(row["id"])] {
			return false
		}
		addIDs(scopes, idsIn(row, "scopes"))
		addIDs(tags, idsIn(row, "tags"))
		return true
	})
	c.keep("scopes.jsonl", func(row tableRow) bool { return scopes[text(row["scope_id"])] })
	c.keep("scope_tags.jsonl", func(row tableRow) bool {
		if !scopes[text(row["scope_id"])] {
			return false
		}
		tags[text(row["tag_id"])] = true
		return true
	})
	implied(tags, tables["tag_relations.jsonl"])
	dimensions := map[string]bool{}
	c.keep("tags.jsonl", func(row tableRow) bool {
		if !tags[text(row["tag_id"])] {
			return false
		}
		dimensions[text(row["dimension_id"])] = true
		return true
	})
	for _, file := range []string{"tag_relations.jsonl", "tag_matchers.jsonl"} {
		c.keep(file, func(row tableRow) bool { return tags[text(row["tag_id"])] })
	}
	c.keep("dimensions.jsonl", func(row tableRow) bool { return dimensions[text(row["dimension_id"])] })
	c.keep(format.RulebookRowFile, func(tableRow) bool { return true })
	return c.out
}

// cutting is one rulebook's tables as they are cut.
type cutting struct{ tables, out map[string][]tableRow }

// keep passes the wanted rows of file, with the columns that pass.
func (c cutting) keep(file string, wanted func(tableRow) bool) {
	columns, filled := cutColumns()[file], heldColumns()[file]
	for _, row := range c.tables[file] {
		if !wanted(row) {
			continue
		}
		cut := tableRow{}
		for _, name := range columns {
			if v, ok := row[name]; ok {
				cut[name] = v
			}
		}
		if file == format.RulebookRowFile {
			heldColumn(cut, "base", func(b *model.Base) {
				if b != nil {
					heldReasons(b.Allow)
				}
			})
			heldColumn(cut, "bases", func(all []model.Base) {
				for _, b := range all {
					heldReasons(b.Allow)
				}
			})
		}
		if filled != "" {
			cut[filled] = jsonString(model.HeldText)
		}
		c.out[file] = append(c.out[file], cut)
	}
}

// heldColumn writes column of row again with the fields a T has and no others,
// after hold. A value that is no T is left out.
func heldColumn[T any](row tableRow, column string, hold func(T)) {
	v, ok := row[column]
	if !ok {
		return
	}
	delete(row, column)
	var as T
	if json.Unmarshal(v, &as) != nil {
		return
	}
	hold(as)
	if data, err := json.Marshal(as); err == nil {
		row[column] = data
	}
}

// heldReasons holds back the reason of each line of allow, as Shown does.
func heldReasons(lines []model.Allow) {
	for i := range lines {
		lines[i].Reason = model.HeldText
	}
}

func addIDs(into map[string]bool, ids []string) {
	for _, id := range ids {
		into[id] = true
	}
}

// implied adds to tags those they imply, and those theirs.
func implied(tags map[string]bool, relations []tableRow) {
	for grown := true; grown; {
		grown = false
		for _, row := range relations {
			if to := text(row["related_tag_id"]); tags[text(row["tag_id"])] && !tags[to] {
				tags[to], grown = true, true
			}
		}
	}
}

// idsIn are the ids the list in column holds, none where it is no such list.
func idsIn(row tableRow, column string) []string {
	var out []string
	if err := renameList(maps.Clone(row), column, func(id string) string {
		out = append(out, id)
		return id
	}); err != nil {
		return nil
	}
	return out
}

// leaveToPublic takes out of cut each dimension, tag and scope that public
// holds too and means the same by, so that the public one's row, with its
// words, is the join's. One that means something else there stays, and is
// written under the rulebook's name as any such is.
func leaveToPublic(cut, public map[string][]tableRow) {
	same := func(file, id string, meaning func(map[string][]tableRow) map[string]string) map[string]bool {
		mine, theirs := meaning(cut), meaning(public)
		out := map[string]bool{}
		for _, row := range cut[file] {
			key := text(row[id])
			if other, ok := theirs[key]; ok && other == mine[key] {
				out[key] = true
			}
		}
		return out
	}
	drop := func(file, id string, gone map[string]bool) {
		cut[file] = slices.DeleteFunc(cut[file], func(row tableRow) bool { return gone[text(row[id])] })
	}
	dimensions := same("dimensions.jsonl", "dimension_id", func(t map[string][]tableRow) map[string]string {
		out := map[string]string{}
		for _, row := range t["dimensions.jsonl"] {
			out[text(row["dimension_id"])] = ""
		}
		return out
	})
	tags := same("tags.jsonl", "tag_id", tagMeanings)
	scopes := same("scopes.jsonl", "scope_id", scopeMeanings)
	drop("dimensions.jsonl", "dimension_id", dimensions)
	for _, file := range []string{"tags.jsonl", "tag_relations.jsonl", "tag_matchers.jsonl"} {
		drop(file, "tag_id", tags)
	}
	for _, file := range []string{"scopes.jsonl", "scope_tags.jsonl"} {
		drop(file, "scope_id", scopes)
	}
}

// tagMeanings are each tag of t with its dimension, and, where it may be two,
// its matchers.
func tagMeanings(t map[string][]tableRow) map[string]string {
	dimension, matchers := matchersOf(t)
	out := map[string]string{}
	for id, of := range dimension {
		out[id] = of
		if !oneTag(of) {
			out[id] += canonical(matchers[id])
		}
	}
	return out
}

// scopeMeanings are each scope of t with the tags it takes and leaves.
func scopeMeanings(t map[string][]tableRow) map[string]string {
	out := map[string]string{}
	for _, row := range t["scopes.jsonl"] {
		out[text(row["scope_id"])] = ""
	}
	tags := map[string][]string{}
	for _, row := range t["scope_tags.jsonl"] {
		id := text(row["scope_id"])
		tags[id] = append(tags[id], canonical(row))
	}
	for id, of := range tags {
		slices.Sort(of)
		out[id] = canonical(of)
	}
	return out
}
