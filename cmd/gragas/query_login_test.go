package main

import (
	"strings"
	"testing"
)

// TestAQuerysRowsShowNoLoginInAnAddress: a row of a rulebook that holds one is
// answered without it, in the table and under --json.
// Risk: a query prints a password a rulebook's row holds.
func TestAQuerysRowsShowNoLoginInAnAddress(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		"book/saved_queries.jsonl": `{"description":"see https://someone:kumquat@host.example/r or ssh://git@host.example/r","name":"ids","sql":"SELECT rule_id FROM rules"}` + "\n",
	})
	for _, args := range [][]string{nil, {"--json"}} {
		code, said := run("book", append([]string{"query", "SELECT description FROM saved_queries"}, args...)...)
		if code != 0 || strings.Contains(said, "quat") || !strings.Contains(said, "see (not shown: it may hold a login) or ssh://git@host.example/r") {
			t.Errorf("%q: exit %d, want the row with no login\n%s", args, code, said)
		}
	}
}

// TestAQueryWithALoginIsAnsweredWithoutIt: over the store the program has, a
// refusal that quotes a login of the SELECT, of a value or of a rulebook's row
// says its kind and not the login, on the screen and under --json, also where the
// database quotes a piece of it alone, and a cut answer says how to go on in
// words. A link and a version are still quoted, and a link repeated.
// Risk: the database's own words, which no fake has, bring a login back.
func TestAQueryWithALoginIsAnsweredWithoutIt(t *testing.T) {
	t.Parallel()
	const login, link = "https://someone:kumquat@host.example/r", "https://host.example/r?id=3"
	const hidden, further = "Conversion Error: the database's words may repeat an address", "the same command with --offset 1"
	dir, run := queryProject(t)
	edit(t, dir, "book/rules.jsonl", `"statement":"Say why."`, `"statement":"see `+login+`"`)
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"a value of the SELECT", []string{"SELECT '" + login + "'::INTEGER"}, 5, hidden},
		{"a value given by name", []string{"SELECT $s::INTEGER", "--param", "s=" + login}, 5, hidden},
		{"a row of the rulebook", []string{"SELECT statement::INTEGER FROM rules WHERE rule_id = 'go.a.1'"}, 5, hidden},
		{"a table's name", []string{`SELECT * FROM "` + login + `"`}, 5, "Catalog Error: the database's words may repeat"},
		{"a long SELECT", []string{"SELECT " + strings.Repeat("1, ", 60) + "'" + login + "', nosuch, " + strings.Repeat("1, ", 60) + "1"}, 5, "Binder Error: the database's words may repeat"},
		{"a password read as a column", []string{"SELECT someone:kumquat@host.example"}, 5, "Binder Error: the database's words may repeat"},
		{"a piece of a login with no scheme", []string{"SELECT split_part('someone:kumquat@host.example', '@', 1)::INTEGER"}, 5, hidden},
		{"a piece of a value given by name", []string{"SELECT split_part($s, '@', 1)::INTEGER", "--param", "s=someone:kumquat@host.example"}, 5, hidden},
		{"a cast beside a mail address", []string{"SELECT 'npm:alias@1.2.3'::INTEGER, 'a@b.example'"}, 5, "Could not convert string 'npm:alias@1.2.3' to INT32"},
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
