package main

import (
	"strings"
	"testing"
)

// TestAQueryWithALoginIsAnsweredWithoutIt: over the store the program has, a
// refusal that quotes a login of the SELECT, of a value or of a rulebook's row
// says its kind and not the login, on the screen and under --json, and a cut
// answer says how to go on in words. A link is still quoted and repeated.
// Risk: the database's own words, which no fake has, bring a login back.
func TestAQueryWithALoginIsAnsweredWithoutIt(t *testing.T) {
	t.Parallel()
	const login, link = "https://someone:kumquat@host.example/r", "https://host.example/r?id=3"
	const hidden, further = "Conversion Error: the database's words may repeat an address", "the same command with --offset 1"
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		"book/saved_queries.jsonl": `{"description":"see ` + login + `","name":"ids","sql":"SELECT rule_id FROM rules"}` + "\n",
	})
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"a value of the SELECT", []string{"SELECT '" + login + "'::INTEGER"}, 5, hidden},
		{"a value given by name", []string{"SELECT $s::INTEGER", "--param", "s=" + login}, 5, hidden},
		{"a row of the rulebook", []string{"SELECT description::INTEGER FROM saved_queries"}, 5, hidden},
		{"a table's name", []string{`SELECT * FROM "` + login + `"`}, 5, "Catalog Error: the database's words may repeat"},
		{"a long SELECT", []string{"SELECT " + strings.Repeat("1, ", 60) + "'" + login + "', nosuch, " + strings.Repeat("1, ", 60) + "1"}, 5, "Binder Error: the database's words may repeat"},
		{"a link", []string{"SELECT '" + link + "'::INTEGER"}, 5, "Could not convert string '" + link + "' to INT32"},
		{"a cut answer", []string{"SELECT rule_id FROM rules WHERE rule_id <> '" + login + "'", "--size-guard", "1"}, 0, further},
		{"a cut answer of a link", []string{"SELECT rule_id FROM rules WHERE rule_id <> '" + link + "'", "--size-guard", "1"}, 0, link},
	} {
		for _, args := range [][]string{c.args, append([]string{"--json"}, c.args...)} {
			code, said := run("book", append([]string{"query"}, args...)...)
			if line := strings.Join(strings.Fields(said), " "); code != c.code || !strings.Contains(line, c.want) || strings.Contains(line, "quat") {
				t.Errorf("%s, %q: exit %d, want %d with %q and the login nowhere\n%s", c.name, args[0], code, c.code, c.want, said)
			}
		}
	}
}
