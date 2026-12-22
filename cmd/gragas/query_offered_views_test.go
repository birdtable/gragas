package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestAQueryOfARulesStandingIsRefused: a query's tables hold less of what
// makes a rule's standing than status reads, so rule_standing is not offered.
// A SELECT that binds it is refused with one sentence however it names it, and
// a SELECT that only holds the word, or binds a table of its own by that name,
// is answered. rules_in_force goes by the status alone and has no standing.
// Risk: a query says a standing that status does not.
func TestAQueryOfARulesStandingIsRefused(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{"book/rules.jsonl": strings.Join([]string{
		`{"rule_id":"go.a.1","statement":"Say why.","strength":"must","status":"active","origin":"authored"}`,
		`{"rule_id":"go.a.2","statement":"Say how.","strength":"should","status":"trial","origin":"authored"}`,
		`{"rule_id":"go.a.3","statement":"Say when.","strength":"must","status":"proposed","origin":"authored"}`,
	}, "\n") + "\n"})
	const sentence = "rule_standing is not offered: a rule's standing is what gragas status says"
	ask := func(folder, sql string) (string, []string) {
		t.Helper()
		_, said := run(folder, "query", sql, "--json")
		var doc struct {
			Word string
			Rows [][]any
		}
		if err := json.Unmarshal([]byte(said), &doc); err != nil {
			t.Fatalf("%s: %v\n%s", sql, err, said)
		}
		rows := []string{doc.Word}
		for _, r := range doc.Rows {
			rows = append(rows, strings.TrimSpace(fmt.Sprintln(r...)))
		}
		return said, rows
	}
	for _, folder := range []string{".", "book"} {
		for _, sql := range []string{
			`SELECT * FROM rule_standing`,
			`SELECT count(*) FROM "rule_standing"`,
			`SELECT rule_id FROM RULE_Standing`,
			`SELECT standing FROM main.rule_standing`,
			`WITH s AS (SELECT * FROM rule_standing) SELECT rule_id FROM s`,
			`SELECT rule_id FROM rules WHERE rule_id IN (SELECT rule_id FROM rule_standing)`,
		} {
			if said, rows := ask(folder, sql); rows[0] == "done" || !strings.Contains(said, sentence) {
				t.Errorf("in %s, %s: %q, want it refused with %q\n%s", folder, sql, rows, sentence, said)
			}
		}
		for _, c := range []struct {
			sql  string
			want []string
		}{
			{`SELECT 'rule_standing' AS word`, []string{"done", "rule_standing"}},
			{`WITH rule_standing AS (SELECT 1 AS n) SELECT n FROM rule_standing`, []string{"done", "1"}},
			{`SELECT rule_id FROM rules_in_force ORDER BY 1`, []string{"done", "go.a.1", "go.a.2"}},
			{`SELECT rule_id FROM rules WHERE status IN ('active', 'trial') ORDER BY 1`, []string{"done", "go.a.1", "go.a.2"}},
		} {
			if said, rows := ask(folder, c.sql); !slices.Equal(rows, c.want) {
				t.Errorf("in %s, %s: %q, want %q\n%s", folder, c.sql, rows, c.want, said)
			}
		}
		if said, rows := ask(folder, `SELECT standing FROM rules_in_force`); rows[0] == "done" || !strings.Contains(said, `standing\" not found`) {
			t.Errorf("in %s, the standing of rules_in_force: %q, want no such column\n%s", folder, rows, said)
		}
	}
}
