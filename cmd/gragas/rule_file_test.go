package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A rulebook's folder holds no table of rules: a rule is one line of a rule
// file, its bindings and the rest in it. The tests here say what a rule holds as
// the rows the store answers with, and writeRows puts those rows into the lines.

// ruleRows is the rule file the seeded rules stand in: the one init's part takes.
const ruleRows = "core/base/rules/general.jsonl"

// rowKeys is the key of a rule line that each table's rows fill.
func rowKeys() map[string]string {
	return map[string]string{
		"rule_scopes.jsonl": "scopes", "rule_tags.jsonl": "tags", "rule_reasoning.jsonl": "reasoning",
		"rule_sources.jsonl": "sources", "rule_relations.jsonl": "relations", "exemptions.jsonl": "exemptions",
		"example_pairs.jsonl": "pairs", "bindings.jsonl": "bindings",
	}
}

// lineOrder is the order a rule line's keys stand in, and bindingOrder that of a
// binding's.
func lineOrder() []string {
	return []string{"id", "statement", "strength", "status", "replaced_by", "review_by", "zero_by", "origin",
		"files", "scopes", "tags", "reasoning", "sources", "relations", "exemptions", "pairs", "bindings"}
}

func bindingOrder() []string {
	return []string{"tool", "target", "entry", "value", "severity", "rung", "run_point", "pair", "pair_path",
		"reason", "misses", "fills", "options", "remedy", "tightens", "checker", "owner"}
}

type ruleLineRows = map[string]json.RawMessage

// isRows says whether the file name is a table whose rows a rule line holds.
func isRows(name string) bool {
	_, ok := rowKeys()[path.Base(name)]
	return ok || path.Base(name) == "rules.jsonl"
}

// ruleLine is one line of a rule file and the file it stands in.
type ruleLine struct {
	file string
	keys ruleLineRows
}

// ruleLines is every line of the rule files of book, the files in their
// paths' order.
func ruleLines(t *testing.T, book string) []ruleLine {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(book, "*", "*", "rules", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var out []ruleLine
	for _, f := range files {
		held, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, keys := range rowsOf(t, f, string(held)) {
			out = append(out, ruleLine{f, keys})
		}
	}
	return out
}

// writeRows writes the rows of the rule tables in tables, by file name, into the
// rule files of the rulebook folder book. The rows of rules.jsonl are the rules
// the book then holds, each in the file it stood in, a new one in ruleRows, and
// a row written twice stands twice. The rows of any other table take the place
// of that key on every line: a rule they don't name loses it.
func writeRows(t *testing.T, book string, tables map[string]string) {
	t.Helper()
	lines := ruleLines(t, book)
	files := map[string]bool{}
	for _, l := range lines {
		files[l.file] = true
	}
	if body, ok := tables["rules.jsonl"]; ok {
		held := map[string]ruleLine{}
		for _, l := range lines {
			held[text(t, l.keys, "id")] = l
		}
		lines = nil
		for _, row := range rowsOf(t, "rules.jsonl", body) {
			id := text(t, row, "rule_id")
			delete(row, "rule_id")
			rename(row, "replaced_by_rule_id", "replaced_by")
			row["id"] = quoted(t, id)
			l := ruleLine{filepath.Join(book, filepath.FromSlash(ruleRows)), row}
			if was, ok := held[id]; ok {
				l.file = was.file
				for _, key := range rowKeys() {
					if v := was.keys[key]; v != nil {
						row[key] = v
					}
				}
			}
			files[l.file] = true
			lines = append(lines, l)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(tables)) {
		key, ok := rowKeys()[name]
		if !ok {
			continue
		}
		byRule := map[string][]ruleLineRows{}
		for _, row := range rowsOf(t, name, tables[name]) {
			id := text(t, row, "rule_id")
			delete(row, "rule_id")
			byRule[id] = append(byRule[id], row)
		}
		named := map[string]bool{}
		for _, l := range lines {
			id := text(t, l.keys, "id")
			delete(l.keys, key)
			if held := byRule[id]; held != nil {
				named[id] = true
				l.keys[key] = keyOf(t, key, slices.Clone(held))
			}
		}
		for id := range byRule {
			if !named[id] {
				t.Fatalf("%s names %s, which no rule line holds", name, id)
			}
		}
	}
	out := map[string]*bytes.Buffer{}
	for f := range files {
		out[f] = &bytes.Buffer{}
	}
	for _, l := range lines {
		for k, v := range l.keys {
			if string(v) == "null" {
				delete(l.keys, k)
			}
		}
		out[l.file].Write(object(t, l.keys, lineOrder()))
		out[l.file].WriteByte('\n')
	}
	for f, b := range out {
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// readRows is the rows of the rule table name as the rule files of book hold
// them, one JSON object a line with its keys in alphabetical order.
func readRows(t *testing.T, book, name string) string {
	t.Helper()
	var out strings.Builder
	row := func(r ruleLineRows) {
		out.Write(marshalled(t, r))
		out.WriteByte('\n')
	}
	for _, l := range ruleLines(t, book) {
		id := l.keys["id"]
		if name == "rules.jsonl" {
			r := maps.Clone(l.keys)
			for _, key := range rowKeys() {
				delete(r, key)
			}
			delete(r, "id")
			r["rule_id"] = id
			rename(r, "replaced_by", "replaced_by_rule_id")
			row(r)
			continue
		}
		held := l.keys[rowKeys()[name]]
		if held == nil {
			continue
		}
		if name == "rule_reasoning.jsonl" {
			var r ruleLineRows
			decode(t, held, &r)
			r["rule_id"] = id
			row(r)
			continue
		}
		if name == "rule_relations.jsonl" {
			var by map[string][]string
			decode(t, held, &by)
			for _, relation := range slices.Sorted(maps.Keys(by)) {
				for _, other := range by[relation] {
					row(ruleLineRows{"rule_id": id, "relation": quoted(t, relation), "related_rule_id": quoted(t, other)})
				}
			}
			continue
		}
		var list []json.RawMessage
		decode(t, held, &list)
		for i, v := range list {
			r := ruleLineRows{"rule_id": id}
			switch name {
			case "rule_scopes.jsonl":
				r["scope_id"] = v
			case "rule_tags.jsonl":
				r["tag_id"] = v
			default:
				decode(t, v, &r)
				r["rule_id"] = id
				switch name {
				case "rule_sources.jsonl":
					rename(r, "ref", "source_id")
					rename(r, "where", "location")
					r["n"] = marshalled(t, i+1)
				case "exemptions.jsonl":
					rename(r, "scope", "scope_id")
				case "bindings.jsonl":
					rename(r, "tool", "tool_id")
					rename(r, "value", "entry_value")
					r["n"] = marshalled(t, i+1)
				}
			}
			row(r)
		}
	}
	return out.String()
}

func decode(t *testing.T, raw json.RawMessage, into any) {
	t.Helper()
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
}

// keyOf is the value of a rule line's key, from the rows of one rule.
func keyOf(t *testing.T, key string, rows []ruleLineRows) json.RawMessage {
	t.Helper()
	if slices.ContainsFunc(rows, func(r ruleLineRows) bool { return r["n"] != nil }) {
		slices.SortStableFunc(rows, func(a, b ruleLineRows) int { return bytes.Compare(a["n"], b["n"]) })
	}
	var list []json.RawMessage
	switch key {
	case "reasoning":
		return object(t, rows[0], []string{"definition", "pros", "cons", "decision"})
	case "relations":
		by := map[string][]string{}
		for _, r := range rows {
			by[text(t, r, "relation")] = append(by[text(t, r, "relation")], text(t, r, "related_rule_id"))
		}
		return marshalled(t, by)
	}
	for _, r := range rows {
		delete(r, "n")
		switch key {
		case "scopes":
			list = append(list, r["scope_id"])
		case "tags":
			list = append(list, r["tag_id"])
		case "sources":
			rename(r, "source_id", "ref")
			rename(r, "location", "where")
			list = append(list, object(t, r, []string{"ref", "where", "says", "backs"}))
		case "exemptions":
			rename(r, "scope_id", "scope")
			list = append(list, object(t, r, []string{"scope", "reason"}))
		case "pairs":
			list = append(list, object(t, r, []string{"number", "target"}))
		case "bindings":
			rename(r, "tool_id", "tool")
			rename(r, "entry_value", "value")
			list = append(list, object(t, r, bindingOrder()))
		}
	}
	return marshalled(t, list)
}

// object is the object of row with its keys in the order given. A key the order
// does not name fails the test, so that none is dropped unseen.
func object(t *testing.T, row ruleLineRows, order []string) json.RawMessage {
	t.Helper()
	var parts []string
	for _, k := range order {
		if v, ok := row[k]; ok && string(v) != "null" {
			parts = append(parts, string(quoted(t, k))+":"+string(v))
		}
	}
	for k := range row {
		if !slices.Contains(order, k) {
			t.Fatalf("a rule line holds no key %q", k)
		}
	}
	return json.RawMessage("{" + strings.Join(parts, ",") + "}")
}

func rowsOf(t *testing.T, name, body string) []ruleLineRows {
	t.Helper()
	var rows []ruleLineRows
	for line := range strings.Lines(body) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var row ruleLineRows
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("%s: %v: %s", name, err, line)
		}
		rows = append(rows, row)
	}
	return rows
}

func rename(row ruleLineRows, from, to string) {
	if v, ok := row[from]; ok {
		delete(row, from)
		row[to] = v
	}
}

func text(t *testing.T, row ruleLineRows, key string) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(row[key], &s); err != nil {
		t.Fatalf("the key %q: %v", key, err)
	}
	return s
}

func quoted(t *testing.T, s string) json.RawMessage {
	t.Helper()
	return marshalled(t, s)
}

// marshalled is v as JSON, its <, > and & as they are.
func marshalled(t *testing.T, v any) json.RawMessage {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for escaped, plain := range map[string]string{`\u003c`: "<", `\u003e`: ">", `\u0026`: "&"} {
		out = bytes.ReplaceAll(out, []byte(escaped), []byte(plain))
	}
	return out
}
