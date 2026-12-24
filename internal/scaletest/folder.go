package scaletest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"
)

// rulebookFile is the least a rulebook's folder says about itself.
const rulebookFile = `{"contract":3,"contribution":"open","decision_required":false,"checker_second_reviewer":false,` +
	`"docs_url":"https://example.com/scale/","explorer_url":"https://example.org/scale/","kind":"base","language":"en",` +
	`"licence_rules":"CC-BY-4.0","name":"scale","reasoning_words":0,"review_days":90,"rule_file_dimensions":[],` +
	`"statement_words":0,"trial_releases":1,"version":"1.0.0"}` + "\n"

// All is the number of rules the book holds: those asked for, and the one
// every file is exempt from.
func (b Book) All() int { return b.rules + 1 }

// Folder is the book as the folder of a rulebook, by path: its rules as lines,
// one file for each area, beside the tables such a folder holds at its top.
// The tables of a project stay out, and so does the exemption by a package's
// scope: a rulebook's folder exempts by paths or kinds alone.
func (b Book) Folder() (map[string][]byte, error) {
	out := map[string][]byte{"rulebook.json": []byte(rulebookFile)}
	lines := ruleLines{of: map[string]*ruleLine{}}
	for _, f := range b.files {
		switch table := strings.TrimSuffix(f.Name, ".jsonl"); table {
		case "dimensions", "scope_tags", "scopes", "sources", "tag_matchers", "tags", "tools":
			out[f.Name] = f.Data
		case "files", "file_tags", "packages", "package_tags", "tag_terms":
		default:
			if err := lines.add(table, f.Data); err != nil {
				return nil, fmt.Errorf("scaletest: %s: %w", f.Name, err)
			}
		}
	}
	return out, lines.byArea(out)
}

// packageScope is the scope of the seeds that holds packages and no file.
const packageScope = "web-app"

// ruleLine is one rule as its line is written: its own keys, the lists beside
// them and its relations by their name.
type ruleLine struct {
	keys      map[string]any
	lists     map[string][]any
	relations map[string][]any
}

// ruleLines are the lines, with the rules in the order they came.
type ruleLines struct {
	of  map[string]*ruleLine
	ids []string
}

func (l *ruleLines) line(id string) *ruleLine {
	if l.of[id] == nil {
		l.of[id] = &ruleLine{keys: map[string]any{"id": id}, lists: map[string][]any{}, relations: map[string][]any{}}
		l.ids = append(l.ids, id)
	}
	return l.of[id]
}

// add puts each row of a table of rules into its rule's line.
func (l *ruleLines) add(table string, data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	for {
		var row map[string]any
		if err := d.Decode(&row); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("read a row: %w", err)
		}
		id := fmt.Sprint(row["rule_id"])
		delete(row, "rule_id")
		if err := l.line(id).add(table, row); err != nil {
			return err
		}
	}
}

// add puts a row, without its rule_id, where its table goes in the line. A
// row's place n is the line's own.
func (r *ruleLine) add(table string, row map[string]any) error {
	list := func(key string, item any) { r.lists[key] = append(r.lists[key], item) }
	renamed := func(from, to string) {
		if v, ok := row[from]; ok {
			row[to] = v
			delete(row, from)
		}
	}
	if table != "rules" {
		delete(row, "n")
	}
	switch table {
	case "exemptions":
		if row["scope_id"] != packageScope {
			renamed("scope_id", "scope")
			list("exemptions", row)
		}
	case "rules":
		maps.Copy(r.keys, row)
	case "rule_reasoning":
		r.keys["reasoning"] = row
	case "rule_relations":
		name := fmt.Sprint(row["relation"])
		r.relations[name] = append(r.relations[name], row["related_rule_id"])
	case "rule_scopes":
		list("scopes", row["scope_id"])
	case "rule_tags":
		list("tags", row["tag_id"])
	case "rule_sources":
		renamed("source_id", "ref")
		renamed("location", "where")
		list("sources", row)
	case "example_pairs":
		list("pairs", row)
	case "bindings":
		renamed("tool_id", "tool")
		renamed("entry_value", "value")
		list("bindings", row)
	default:
		return errors.New("a rulebook's folder has no place for this table")
	}
	return nil
}

// byArea writes each line into the rule file of its rule's area, the first
// step of its id.
func (l *ruleLines) byArea(out map[string][]byte) error {
	for _, id := range l.ids {
		r := l.of[id]
		for key, list := range r.lists {
			r.keys[key] = list
		}
		if len(r.relations) > 0 {
			r.keys["relations"] = r.relations
		}
		line, err := json.Marshal(r.keys)
		if err != nil {
			return fmt.Errorf("scaletest: the line of %s: %w", id, err)
		}
		area, _, _ := strings.Cut(id, ".")
		name := "core/" + area + "/rules/all.jsonl"
		out[name] = append(append(out[name], line...), '\n')
	}
	return nil
}
