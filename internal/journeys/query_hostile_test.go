package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The hostile cases of query that TestAHostileQueryIsRefusedAndLeavesTheRulebookAsItWas
// does not ask, since it runs in a rulebook's folder alone: a project, where a
// query is run again to judge it and a named path also reaches git, the rules
// for a file, each limit of a query, and a tag and a dimension named in SQL.

// sqlName is SQL where a name is expected. It is a file name on every system.
const sqlName = `x'); DROP TABLE rules; --.go`

// addTo appends rows to the file name of dir, and makes it where it is not.
func addTo(t *testing.T, dir, name string, rows ...string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	was, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(was, strings.Join(rows, "\n")+"\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestAHostileQueryOfAProjectIsRefusedAndLeavesItAsItWas: the built binary, in
// a project, refuses a query of each kind that is refused in a rulebook's
// folder, and the statement forms that one does not ask: a table read from a
// file, a database exported, imported or made, an extension by its path, a
// secret, and a function that runs SQL it is given as text. A path no file can
// have is refused with a SELECT and without. A name made of SQL, of a git
// option or of a git pattern is only a name: the file that has it is found, and
// any other matches nothing. After all of them no server was reached, and the
// project, its git objects, the folder outside and the home are as they were.
// Risk: the project's way to an answer, which is not the rulebook's, runs what
// the rulebook's refuses, or hands git an option.
func TestAHostileQueryOfAProjectIsRefusedAndLeavesItAsItWas(t *testing.T) {
	t.Parallel()
	dir, env := queryRulesProject(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	addTo(t, dir, "a/"+sqlName, "package main")
	const outsideWord = "found-outside"
	outside := t.TempDir()
	csv, made := filepath.ToSlash(filepath.Join(outside, "outside.csv")), filepath.ToSlash(filepath.Join(outside, "made"))
	addTo(t, outside, "outside.csv", "word", outsideWord)
	url, hits := visits(t)
	objects := filepath.Join(dir, ".git", "objects")
	kept := map[string]string{"the project": dir, "its git objects": objects, "the folder outside": outside, "the home folder": env[homeKey]}
	before := map[string]map[string]string{}
	for what, folder := range kept {
		before[what] = readTree(t, folder)
	}

	// as in the rulebook's folder, nothing is asked that could fetch an
	// extension until the guards are seen to hold
	first := "INSTALL nosuch FROM '" + url + "'"
	if r := queryRun(t, dir, env, "", first); r.code != 5 || hits.Load() != 0 {
		t.Fatalf("%q: exit %d, the listener reached %d times, want 5 and 0, and nothing further is asked\n%s%s", first, r.code, hits.Load(), r.stdout, r.stderr)
	}
	off := queryJSON(t, dir, env, "", "SELECT current_setting('enable_external_access'), current_setting('autoload_known_extensions'), current_setting('autoinstall_known_extensions')")
	if len(off.Rows) != 1 || !slices.Equal(off.Rows[0], []any{false, false, false}) {
		t.Fatalf("external access, autoload and autoinstall are %v, want all off, and nothing further is asked", off.Rows)
	}

	type ask struct {
		what, stdin string
		args        []string
	}
	var asks []ask
	for what, queries := range map[string][]string{
		"a write": {
			"DELETE FROM rules", "WITH d AS (DELETE FROM files RETURNING path) SELECT * FROM d", "SELECT 1; DROP TABLE files",
			"COPY files TO '" + made + ".csv'", "COPY rules FROM '" + csv + "'", "EXPORT DATABASE '" + made + "'", "IMPORT DATABASE '" + outside + "'",
			"ATTACH '" + made + ".db' AS made", "CREATE SECRET s (TYPE s3)",
		},
		"a file read": {
			"SELECT * FROM read_csv('" + csv + "')", "SELECT * FROM '" + csv + "'", "SELECT content FROM read_blob('" + csv + "')",
			"SELECT * FROM sniff_csv('" + csv + "')", "SELECT rule_id, (SELECT content FROM read_text('" + csv + "')) FROM rules",
			"SELECT * FROM read_text('a/main.go')",
		},
		"a network read":    {"SELECT * FROM read_csv('" + url + "/x.csv')", "SELECT * FROM '" + url + "/x.parquet'"},
		"an extension load": {"LOAD '" + made + ".duckdb_extension'", "SELECT ST_Point(1, 2)"},
		"a changed setting": {"SET enable_external_access = true", "SELECT 1; SET lock_configuration = false", "CALL enable_logging()"},
		"SQL given as text": {
			"SELECT * FROM query('SELECT rule_id FROM rules')", "SELECT * FROM query_table('rules')",
			"SELECT * FROM json_execute_serialized_sql(json_serialize_sql('SELECT 1'))",
		},
	} {
		for _, q := range queries {
			asks = append(asks, ask{what: what, args: []string{q}})
		}
	}
	const files = "SELECT path FROM files WHERE list_contains($files, path)"
	for _, name := range []string{"", "../outside.go", "a/../../outside.go", "/outside/main.go", "a\x1b[2Jb.go", "a\u202eb.go", "a\nb.go"} {
		asks = append(asks, ask{what: "a hostile name with a SELECT", args: []string{files, "--file=" + name}})
		if strings.Contains(name, "\n") { // a line of standard input holds none
			asks = append(asks, ask{what: "a hostile name with none", args: []string{"--file=" + name}})
		} else {
			asks = append(asks, ask{what: "a hostile line with none", stdin: "a/main.go\n" + name + "\n", args: []string{"--files-from", "-"}})
		}
	}
	t.Run("refused", func(t *testing.T) {
		for _, a := range asks {
			t.Run(a.what, func(t *testing.T) {
				t.Parallel()
				r := queryRun(t, dir, env, a.stdin, a.args...)
				if said := r.stdout + r.stderr; r.code != 5 || !strings.Contains(said, "refused") || strings.Contains(said, outsideWord) {
					t.Errorf("%q: exit %d, want 5, the word refused and nothing of the file\n%s", a.args, r.code, said)
				}
			})
		}
	})

	names := []string{"-w", "--output=made", "--stdin", ":(top)a/main.go", ":!a", "a/*", `"a/main.go"`, `a/"x".go`, "' OR '1'='1"}
	for _, name := range names[:2] { // the shape of a git option, as an argument of its own
		if doc := queryJSON(t, dir, env, "", files, "--file="+name); len(doc.Rows) != 0 {
			t.Errorf("the name %q finds %v, want no file", name, doc.Rows)
		}
	}
	lines := strings.Join(append(names, "a/"+sqlName), "\n") + "\n"
	if doc := queryJSON(t, dir, env, lines, files, "--files-from", "-"); len(doc.Rows) != 1 || !slices.Equal(doc.Rows[0], []any{"a/" + sqlName}) {
		t.Errorf("the hostile names find %v, want the one file that has its name", doc.Rows)
	}
	if r := queryRun(t, dir, env, "", "--file", "a/"+sqlName); r.code != 0 || !strings.Contains(r.stdout, "go.errors.1") || !strings.Contains(r.stdout, "go.errors.2") {
		t.Errorf("the rules for the file named in SQL: exit %d, want 0 and both rules\n%s%s", r.code, r.stdout, r.stderr)
	}

	if n := hits.Load(); n != 0 {
		t.Errorf("the listener was reached %d times, want 0", n)
	}
	for what, folder := range kept {
		if changed := changedFiles(before[what], readTree(t, folder)); len(changed) != 0 {
			t.Errorf("%s changed under the hostile queries: %v", what, changed)
		}
	}
}

// TestAQueryPastEachLimitIsRefusedByTheBinary: a query past the rows, the
// bytes, the time or the memory a query may take ends refused, prints no part
// of its answer, and leaves the rulebook as it was. Memory may end by the time
// on a slow machine, so either reason is taken for it.
// Risk: a limit the store holds that the program is not given, or an answer
// cut at a limit that looks whole.
func TestAQueryPastEachLimitIsRefusedByTheBinary(t *testing.T) {
	t.Parallel()
	dir, env := queryBook(t), ruleEnv(t)
	before := readTree(t, dir)
	const tooLong = "ran longer than a query may"
	t.Run("limits", func(t *testing.T) {
		for name, c := range map[string]struct {
			sql  string
			says []string
		}{
			"rows":   {"SELECT range AS n FROM range(100001)", []string{"more rows than a query may give"}},
			"bytes":  {"SELECT repeat('x', 67108864) AS n", []string{"larger than a query may give"}},
			"time":   {"SELECT sum(hash(range)) AS n FROM range(1000000000000000)", []string{tooLong}},
			"memory": {"SELECT list(range) AS n FROM range(500000000)", []string{"memory", tooLong}},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				r := queryRun(t, dir, env, "", c.sql, "--json")
				said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
				if len(said) > 4000 {
					t.Fatalf("exit %d with %d bytes said, want a refusal alone", r.code, len(said))
				}
				if r.code != 5 || !slices.ContainsFunc(c.says, func(s string) bool { return strings.Contains(said, s) }) {
					t.Errorf("exit %d, want 5 saying one of %q\n%s", r.code, c.says, said)
				}
			})
		}
	})
	if changed := changedFiles(before, readTree(t, dir)); len(changed) != 0 {
		t.Errorf("the rulebook changed under the queries past a limit: %v", changed)
	}
}

// TestATagNamedInSQLIsOnlyARow: a dimension, a tag and a scope whose names are
// SQL are read as rows, by a SELECT that is given the name and by the rules for
// a file, whose rule holds by that tag; every rule is there after.
// Risk: a rulebook taken from another writes a part of the query that reads it.
func TestATagNamedInSQLIsOnlyARow(t *testing.T) {
	t.Parallel()
	dir, env := queryRulesProject(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	const dimension, tag, scope = `d'; DROP TABLE rules; --`, `"select" * FROM rules; DELETE FROM tags; --`, `s') OR ('1'='1`
	row := func(cells map[string]any) string {
		t.Helper()
		b, err := json.Marshal(cells)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	addTo(t, dir, "book/dimensions.jsonl", row(map[string]any{"dimension_id": dimension, "description": "d", "when_missing": "nothing"}))
	addTo(t, dir, "book/tags.jsonl", row(map[string]any{"tag_id": tag, "dimension_id": dimension, "description": "d"}))
	addTo(t, dir, "book/tag_matchers.jsonl", row(map[string]any{"tag_id": tag, "matcher_kind": "path", "pattern": "a/main.go"}))
	addTo(t, dir, "book/scopes.jsonl", row(map[string]any{"scope_id": scope, "description": "d"}))
	addTo(t, dir, "book/scope_tags.jsonl", row(map[string]any{"scope_id": scope, "tag_id": tag, "is_excluded": false}))
	addTo(t, dir, "book/rule_scopes.jsonl", row(map[string]any{"rule_id": "go.errors.2", "scope_id": scope}))
	addTo(t, dir, "a/other.go", "package main")
	before := readTree(t, dir)

	doc := queryJSON(t, dir, env, "", "SELECT dimension_id, tag_id FROM tags WHERE dimension_id = $d", "--param", "d="+dimension)
	if len(doc.Rows) != 1 || !slices.Equal(doc.Rows[0], []any{dimension, tag}) {
		t.Errorf("the tag of the dimension named in SQL = %v, want its one row", doc.Rows)
	}
	for file, held := range map[string]bool{"a/main.go": true, "a/other.go": false} {
		r := queryRun(t, dir, env, "", "--file", file)
		if r.code != 0 || !strings.Contains(r.stdout, "go.errors.1") || strings.Contains(r.stdout, "go.errors.2") != held {
			t.Errorf("the rules for %s: exit %d, want 0, go.errors.1, and go.errors.2 %v\n%s%s", file, r.code, held, r.stdout, r.stderr)
		}
	}
	if doc := queryJSON(t, dir, env, "", "SELECT rule_id FROM rules"); len(doc.Rows) != 3 {
		t.Errorf("the rules after = %v, want all three", doc.Rows)
	}
	if changed := changedFiles(before, readTree(t, dir)); len(changed) != 0 {
		t.Errorf("the project changed: %v", changed)
	}
}

// TestAQueryGivenMorePathsThanItTakesIsRefusedByTheBinary: --files-from - with
// as many lines as a query takes is answered, and one line more is refused
// before anything is asked, leaving the rulebook as it was.
func TestAQueryGivenMorePathsThanItTakesIsRefusedByTheBinary(t *testing.T) {
	t.Parallel()
	const most = 100_000
	dir, env := queryBook(t), ruleEnv(t)
	before := readTree(t, dir)
	for _, tc := range []struct {
		name  string
		lines int
		code  int
		says  string
	}{
		{"at the limit", most, 0, "100000"},
		{"one past it", most + 1, 5, "standard input holds more than 100000 paths"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := queryRun(t, dir, env, strings.Repeat("a\n", tc.lines), "SELECT len($files) AS n", "--files-from", "-", "--json")
			said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
			if r.code != tc.code || !strings.Contains(said, tc.says) {
				t.Errorf("exit %d, want %d saying %q\n%.4000s", r.code, tc.code, tc.says, said)
			}
		})
	}
	if changed := changedFiles(before, readTree(t, dir)); len(changed) != 0 {
		t.Errorf("the rulebook changed under the queries: %v", changed)
	}
}
