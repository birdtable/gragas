package main

import (
	"slices"
	"strings"
	"testing"
)

// TestASavedQueryIsRunByItsName: in a project, a shipped query and the
// rulebook's own run by name through query, with their values; a name that is
// not there, and a value the query reads that was not given, end usage and
// answer no row.
// Risk: a name typed wrong answered as a SELECT, or a query run with a value
// missing that reads as no rule.
func TestASavedQueryIsRunByItsName(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		"book/tag_terms.jsonl":     `{"tag_id":"go.a","term":"integration"}` + "\n",
		"book/rule_tags.jsonl":     `{"rule_id":"go.a.2","tag_id":"go.a"}` + "\n",
		"book/saved_queries.jsonl": `{"description":"d","name":"of-strength","sql":"SELECT rule_id FROM rules WHERE strength = $s ORDER BY 1"}` + "\n",
	})
	for _, c := range []struct {
		name string
		args []string
		code int
		want []string
		not  string
	}{
		{"find", []string{"find", "--param", "words=integration"}, 0, []string{"go.a.2"}, "go.a.1"},
		{"the rulebook's own", []string{"of-strength", "--param", "s=should"}, 0, []string{"go.a.2"}, "go.a.1"},
		{"the rules for a file", []string{"rules-for-files", "--file", "a/main.go"}, 0, []string{"go.a.1", "go.a.3"}, "go.a.2"},
		{"a slip", []string{"fnd"}, 2, []string{`did you mean "find"`, "find, of-strength, rules-for-files"}, "go.a."},
		{"no words", []string{"find"}, 2, []string{"--param words="}, "go.a."},
		{"no value", []string{"of-strength"}, 2, []string{"--param s="}, "go.a."},
		{"no path", []string{"rules-for-files"}, 2, []string{"--file"}, "go.a."},
	} {
		code, said := run(".", append([]string{"query"}, c.args...)...)
		line := strings.Join(strings.Fields(said), " ")
		missing := slices.ContainsFunc(c.want, func(w string) bool { return !strings.Contains(line, w) })
		if code != c.code || missing || strings.Contains(line, c.not) {
			t.Errorf("%s: exit %d, want %d with %q and no %q\n%s", c.name, code, c.code, c.want, c.not, said)
		}
	}
}
