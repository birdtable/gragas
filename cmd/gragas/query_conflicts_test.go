package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestAQuerysEntryConflictsAreTheOpenConflicts: entry_conflicts has a row for
// each rule in each open conflict of the rulebook's own files, numbered in the
// order the entries first appear, with check's sentence and fix. A project's
// query holds none.
// Risk: a conflict is listed under one of its rules only, two conflicts share
// a number, or the page words a conflict otherwise than check does.
func TestAQuerysEntryConflictsAreTheOpenConflicts(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	bind := func(rule, entry, severity string) string {
		return fmt.Sprintf(`{"rule_id":%q,"n":%d,"tool_id":"linter","target":"source","entry":%q,"entry_value":"on","severity":%q,"rung":1,"run_point":"edit"}`,
			rule, map[string]int{"z": 1, "a": 2}[entry], entry, severity) + "\n"
	}
	writeFiles(t, dir, map[string]string{
		"book/tools.jsonl": `{"tool_id":"linter","description":"d","hand_written_presets":false}` + "\n",
		"book/bindings.jsonl": bind("go.a.1", "z", "error") + bind("go.a.1", "a", "error") +
			bind("go.a.2", "z", "warning") + bind("go.a.3", "a", "warning"),
	})
	const all = "SELECT n, rule_id, tool, target, key, differs, message, fix FROM entry_conflicts ORDER BY n, rule_id"
	rows := func(folder string) []string {
		code, said := run(folder, "query", all, "--json")
		var doc struct{ Rows [][]any }
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
			t.Fatalf("in %s: exit %d, %v\n%s", folder, code, err, said)
		}
		var got []string
		for _, r := range doc.Rows {
			got = append(got, strings.TrimSpace(fmt.Sprintln(r...)))
		}
		return got
	}
	line := func(n int, rule, entry, others string) string {
		return fmt.Sprintf("%d %s linter source %s [severity] linter source: %s is set differently by %s (severity), so neither binding ships change the bindings list of go.a.1, or record a decision in decisions.jsonl",
			n, rule, entry, entry, others)
	}
	want := []string{
		line(1, "go.a.1", "z", "go.a.1 and go.a.2"), line(1, "go.a.2", "z", "go.a.1 and go.a.2"),
		line(2, "go.a.1", "a", "go.a.1 and go.a.3"), line(2, "go.a.3", "a", "go.a.1 and go.a.3"),
	}
	if got := rows("book"); !slices.Equal(got, want) {
		t.Errorf("in the rulebook:\n got %q\nwant %q", got, want)
	}
	if got := rows("."); len(got) != 0 {
		t.Errorf("in the project: %q, want none", got)
	}
}
