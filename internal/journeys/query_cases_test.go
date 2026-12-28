package journeys

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// casesProject is queryRulesProject with what the query cases ask for besides
// its rules: concerns, a rule's reasoning, a linter's entry and a guide.
func casesProject(t *testing.T) string {
	t.Helper()
	dir := queryRulesProject(t)
	book := filepath.Join(dir, "book")
	add := func(table string, rows ...string) {
		old, err := os.ReadFile(filepath.Join(book, table))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		data := string(old)
		for _, row := range rows {
			data += row + "\n"
		}
		put(t, book, map[string]string{table: data})
	}
	add("tags.jsonl", `{"tag_id":"go.security","dimension_id":"concern","description":"Security."}`,
		`{"tag_id":"go.output","dimension_id":"concern","description":"Output."}`)
	add("tag_relations.jsonl", `{"related_tag_id":"go","relation":"implies","tag_id":"go.security"}`,
		`{"related_tag_id":"go","relation":"implies","tag_id":"go.output"}`)
	var head map[string]any
	data, err := os.ReadFile(filepath.Join(book, "rulebook.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &head); err != nil {
		t.Fatal(err)
	}
	head["guides"] = []map[string]any{{"part": "go", "source_id": "s1", "title": "Errors", "tags": []string{"go"}}}
	if data, err = json.Marshal(head); err != nil {
		t.Fatal(err)
	}
	put(t, book, map[string]string{"rulebook.json": string(data) + "\n"})
	add("tools.jsonl", `{"tool_id":"standin","description":"a stand-in","hand_written_presets":false}`)
	put(t, book, map[string]string{"base/go/guide.md": "# Errors\n\nRead this first.\n\n## Wrap\n\nwrap it\n\n## Exit\n\nexit once\n"})
	editRule(t, book, "go.errors.1", map[string]any{
		"tags":      []string{"go.security"},
		"reasoning": map[string]any{"definition": "An error says what failed."},
		"pairs":     []map[string]any{{"number": 1, "target": "source"}},
		"bindings": []map[string]any{{
			"tool": "standin", "target": "source", "entry": "no-bare", "severity": "error",
			"rung": 0, "run_point": "push", "pair": 1, "pair_path": "src/x.txt",
		}},
	})
	editRule(t, book, "go.errors.2", map[string]any{"tags": []string{"go.output"}})
	return dir
}

// TestTheQueryCases: the built binary answers, in a project, what an agent and
// a rulebook's owner ask of the tables: the rules of a file, one concern, one
// rule in full, a guide in steps, the rule behind a linter's entry, the changed
// files before a commit, the vocabulary and an owner's checks.
// Risk: a table or a column that a caller's own query reads changes, and every
// query written against it answers nothing or is refused.
func TestTheQueryCases(t *testing.T) {
	t.Parallel()
	dir, env := casesProject(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	const unheld = "NOT EXISTS (SELECT 1 FROM bindings b WHERE b.rule_id = r.rule_id)"
	for _, c := range []struct {
		what, stdin string
		args        []string
		want        string
	}{
		{"the rules of a file", "", []string{
			"SELECT DISTINCT rule_id, strength FROM file_rules JOIN rules USING (rule_id) WHERE status = 'active' ORDER BY rule_id",
			"--file", "a/main.go",
		}, "[[go.errors.1 must] [go.errors.2 must]]"},
		{"a file's rules counted by concern", "", []string{
			"SELECT t.tag_id, count(DISTINCT f.rule_id) FROM file_rules f JOIN rule_tags r USING (rule_id) JOIN tags t USING (tag_id) " +
				"WHERE t.dimension_id = 'concern' GROUP BY t.tag_id ORDER BY t.tag_id",
			"--file", "a/main.go",
		}, "[[go.output 1] [go.security 1]]"},
		{"then one concern of the file", "", []string{
			"SELECT DISTINCT rule_id FROM file_rules JOIN rule_tags USING (rule_id) WHERE tag_id = 'go.output'", "--file", "a/main.go",
		}, "[[go.errors.2]]"},
		{"a concern across the project", "", []string{
			"SELECT rule_id, statement FROM rules JOIN rule_tags USING (rule_id) WHERE tag_id = 'go.security'",
		}, "[[go.errors.1 Wrap errors.]]"},
		{"one rule in full", "", []string{
			"SELECT statement, definition FROM rules JOIN rule_reasoning USING (rule_id) WHERE rule_id = $id", "--param", "id=go.errors.1",
		}, "[[Wrap errors. An error says what failed.]]"},
		{"the guides of a part", "", []string{
			"SELECT document_id, title FROM documents JOIN document_tags USING (document_id) WHERE tag_id = 'go'",
		}, "[[go Errors]]"},
		{"a guide's headings", "", []string{
			"SELECT heading FROM document_sections WHERE document_id = 'go' ORDER BY n",
		}, "[[Errors] [Wrap] [Exit]]"},
		{"one section of it", "", []string{
			"SELECT trim(body, chr(10)) FROM document_sections WHERE document_id = 'go' AND heading = $heading", "--param", "heading=Exit",
		}, "[[exit once]]"},
		{"the rule behind a linter's entry", "", []string{
			"SELECT rule_id, statement FROM bindings JOIN rules USING (rule_id) WHERE tool_id = 'standin' AND entry = $entry",
			"--param", "entry=no-bare",
		}, "[[go.errors.1 Wrap errors.]]"},
		{"the changed files before a commit", "a/main.go\n", []string{
			"SELECT DISTINCT path, rule_id FROM file_rules f JOIN rules r USING (rule_id) " +
				"WHERE strength = 'must' AND status = 'active' AND " + unheld + " ORDER BY path, rule_id",
			"--files-from", "-",
		}, "[[a/main.go go.errors.2]]"},
		{"the vocabulary", "", []string{
			"SELECT tag_id, count(rule_id) FROM tags JOIN rule_tags USING (tag_id) WHERE dimension_id = 'concern' GROUP BY tag_id ORDER BY tag_id",
		}, "[[go.output 1] [go.security 1]]"},
		{"the rules with no concern", "", []string{
			"SELECT rule_id FROM rules r WHERE NOT EXISTS (SELECT 1 FROM rule_tags x JOIN tags t USING (tag_id) " +
				"WHERE x.rule_id = r.rule_id AND t.dimension_id = 'concern') ORDER BY rule_id",
		}, "[[go.errors.3]]"},
		{"the must rules no tool checks, counted", "", []string{
			"SELECT count(*) FROM rules r WHERE strength = 'must' AND status = 'active' AND " + unheld,
		}, "[[1]]"},
	} {
		if got := fmt.Sprint(queryJSON(t, dir, env, c.stdin, c.args...).Rows); got != c.want {
			t.Errorf("%s: rows %s, want %s", c.what, got, c.want)
		}
	}
}
