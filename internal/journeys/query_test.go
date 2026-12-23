package journeys

import (
	"encoding/json"
	"errors"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/birdtable/go-console/uitest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// queryBook is a rulebook kept as tables that holds two rules, in a folder of
// its own.
func queryBook(t *testing.T) string {
	t.Helper()
	dir := newFolder(t)
	if r := initRun(t, dir, "80", append(initFlags(), "--apply")...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	for name, data := range map[string]string{
		"rules.jsonl": `{"rule_id":"go.errors.1","statement":"Wrap errors.","strength":"must","status":"active","origin":"authored"}` + "\n" +
			`{"rule_id":"go.errors.2","statement":"Name errors.","strength":"should","status":"active","origin":"authored"}` + "\n",
		"sources.jsonl": `{"source_id":"s1","kind":"guide","title":"t","locator":"https://example.test/guide"}` + "\n",
		"rule_sources.jsonl": `{"rule_id":"go.errors.1","source_id":"s1","backs":"statement","n":1}` + "\n" +
			`{"rule_id":"go.errors.2","source_id":"s1","backs":"statement","n":1}` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// kindlessProject is a project that pins queryBook's rulebook beside it, with a
// rule scoped by kind, a kind asked for as when says, and none in the pin; more
// are files beside those.
func kindlessProject(t *testing.T, when string, more map[string]string) string {
	t.Helper()
	dir := newFolder(t)
	files := map[string]string{
		"book/tags.jsonl": `{"tag_id":"go","dimension_id":"part","description":"Go code."}` + "\n" +
			`{"tag_id":"kind.cli","dimension_id":"kind","description":"A command."}` + "\n" +
			`{"tag_id":"kind.library","dimension_id":"kind","description":"A library."}` + "\n",
		"book/tag_relations.jsonl": `{"tag_id":"go","relation":"implies","related_tag_id":"core"}` + "\n",
		"book/scopes.jsonl":        `{"scope_id":"command","description":"A command."}` + "\n",
		"book/scope_tags.jsonl":    `{"scope_id":"command","tag_id":"kind.cli","is_excluded":false}` + "\n",
		"book/rule_scopes.jsonl":   `{"rule_id":"go.errors.1","scope_id":"command"}` + "\n",
		".gragas/pin.json":         `{"format":1,"rulebook":"demo","source":"book","tags":["part:go"]}` + "\n",
		"main.go":                  "package main\n",
	}
	maps.Copy(files, more)
	for name, was := range readTree(t, queryBook(t)) {
		files["book/"+name] = was + files["book/"+name]
	}
	const kind = `"dimension_id":"kind","when_missing":"`
	files["book/dimensions.jsonl"] = strings.Replace(files["book/dimensions.jsonl"], kind+"nothing", kind+when, 1)
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a project"}} {
		configtest.MustGit(t, dir, configtest.Inherited(), args...)
	}
	return dir
}

// queryRulesProject is a project of one package of kind command, with a
// rulebook beside it that holds one rule of that kind, one of every package of
// its part and one proposed.
func queryRulesProject(t *testing.T) string {
	t.Helper()
	dir := newFolder(t)
	book := filepath.Join(dir, "book")
	if err := os.Mkdir(book, 0o750); err != nil {
		t.Fatal(err)
	}
	if r := initRun(t, book, "80", append(initFlags(), "--apply")...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	rule := func(id, statement, status string) string {
		return `{"rule_id":"` + id + `","statement":"` + statement + `","strength":"must","status":"` + status + `","origin":"authored"}`
	}
	backs := func(id string) string { return `{"rule_id":"` + id + `","source_id":"s1","backs":"statement","n":1}` }
	for name, data := range map[string]string{
		"book/tags.jsonl": lines(`{"description":"d","dimension_id":"kind","tag_id":"kind.cli"}`,
			`{"description":"d","dimension_id":"part","tag_id":"go"}`, `{"description":"d","dimension_id":"layer","tag_id":"base"}`),
		// A part is one of a layer, and init wrote relations of tags this book does not keep.
		"book/tag_relations.jsonl": lines(`{"related_tag_id":"base","relation":"implies","tag_id":"go"}`),
		"book/rules.jsonl": lines(rule("go.errors.1", "Wrap errors.", "active"), rule("go.errors.2", "Name errors.", "active"),
			rule("go.errors.3", "Log errors once.", "proposed")),
		"book/sources.jsonl":      lines(`{"source_id":"s1","kind":"guide","title":"t","locator":"https://example.test/guide"}`),
		"book/rule_sources.jsonl": lines(backs("go.errors.1"), backs("go.errors.2")),
		"book/scopes.jsonl":       lines(`{"description":"a command","scope_id":"command"}`),
		"book/scope_tags.jsonl":   lines(`{"is_excluded":false,"scope_id":"command","tag_id":"kind.cli"}`),
		"book/rule_scopes.jsonl":  lines(`{"rule_id":"go.errors.1","scope_id":"command"}`),
		".gragas/pin.json":        `{"format":1,"rulebook":"demo","source":"book","tags":["kind:cli","part:go"]}` + "\n",
		"a/.gragas/manifest.yaml": "format: 1\nparts: [go]\nkinds: [cli]\n",
		"a/main.go":               "package main\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// queryRun runs gragas query in dir with stdin as its standard input.
func queryRun(t *testing.T, dir string, env map[string]string, stdin string, args ...string) result {
	t.Helper()
	c := command(t, dir, env, append([]string{"query"}, args...)...)
	var out, errb strings.Builder
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(stdin), &out, &errb
	code := 0
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("could not run gragas: %v", err)
		}
		code = ee.ExitCode()
	}
	return toolchainMasked(t, result{stdout: out.String(), stderr: errb.String(), code: code})
}

// queryDoc is what a journey reads of the document of query --json.
type queryDoc struct {
	Command, Word string
	Columns       []string
	Rows          [][]any
}

// queryJSON is the document of a query that is answered.
func queryJSON(t *testing.T, dir string, env map[string]string, stdin string, args ...string) queryDoc {
	t.Helper()
	r := queryRun(t, dir, env, stdin, append(args, "--json")...)
	var doc queryDoc
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || r.code != 0 || doc.Command != "query" || doc.Word != "done" {
		t.Fatalf("query %q: exit %d, %v, want one document that ends done\n%s%s", args, r.code, err, r.stdout, r.stderr)
	}
	return doc
}

// visits is a listener on this machine that counts who reaches it: its address
// and the count.
func visits(t *testing.T) (string, *atomic.Int64) {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	hits := &atomic.Int64{}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			hits.Add(1)
			_ = c.Close()
		}
	}()
	return "http://" + ln.Addr().String(), hits
}

// TestAHostileQueryIsRefusedAndLeavesTheRulebookAsItWas: the built binary, in
// a rulebook kept as tables, refuses a query that writes, reads a file or the
// network, loads an extension or changes a setting, and a path no file of the
// folder can have, by --file and by --files-from. Each ends refused (exit 5)
// and prints none of the file it asked for. A name or a value made of SQL is
// only a value: it is answered, matches nothing and runs nothing. After all of
// them no server was reached, no file was written, and every file of the
// rulebook has the bytes it had.
// Risk: a query taken from outside changes the rulebook, or reads or sends
// what the account can. With a guard broken, a query below could make DuckDB
// fetch an extension from its own server, so the test ends at once unless one
// from its own listener is refused and the settings that fetch one are off.
func TestAHostileQueryIsRefusedAndLeavesTheRulebookAsItWas(t *testing.T) {
	t.Parallel()
	dir, env := queryBook(t), ruleEnv(t)
	const outsideWord = "found-outside"
	outside := t.TempDir()
	csv, made := filepath.ToSlash(filepath.Join(outside, "outside.csv")), filepath.ToSlash(filepath.Join(outside, "made.csv"))
	if err := os.WriteFile(filepath.FromSlash(csv), []byte("word\n"+outsideWord+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	url, hits := visits(t)
	before, beside, home := readTree(t, dir), readTree(t, outside), readTree(t, env[homeKey])

	refused := func(what, stdin string, args ...string) {
		t.Helper()
		r := queryRun(t, dir, env, stdin, args...)
		if said := r.stdout + r.stderr; r.code != 5 || !strings.Contains(said, "refused") || strings.Contains(said, outsideWord) {
			t.Errorf("%s, %q: exit %d, want 5, the word refused and nothing of the file\n%s", what, args, r.code, said)
		}
	}
	first := "INSTALL nosuch FROM '" + url + "'"
	if r := queryRun(t, dir, env, "", first); r.code != 5 || hits.Load() != 0 {
		t.Fatalf("%q: exit %d, the listener reached %d times, want 5 and 0, and nothing further is asked\n%s%s", first, r.code, hits.Load(), r.stdout, r.stderr)
	}
	off := queryJSON(t, dir, env, "", "SELECT current_setting('enable_external_access'), current_setting('autoload_known_extensions'), current_setting('autoinstall_known_extensions')")
	if len(off.Rows) != 1 || !slices.Equal(off.Rows[0], []any{false, false, false}) {
		t.Fatalf("external access, autoload and autoinstall are %v, want all off, and nothing further is asked", off.Rows)
	}
	for what, queries := range map[string][]string{
		"a write": {
			"INSERT INTO rules (rule_id) VALUES ('go.errors.9')", "UPDATE rules SET statement = 'x'", "DELETE FROM rules", "DROP TABLE rules",
			"CREATE TABLE more (id VARCHAR)", "COPY rules TO '" + made + "'", "SELECT 1; DELETE FROM rules",
			"WITH d AS (DELETE FROM rules RETURNING rule_id) SELECT * FROM d",
		},
		"a file read": {
			"SELECT * FROM read_csv('" + csv + "')", "SELECT * FROM read_text('" + csv + "')", "SELECT * FROM '" + csv + "'",
			"SELECT * FROM glob('" + csv + "')", "SELECT * FROM read_text('rules.jsonl')", "ATTACH '" + csv + "' AS other",
		},
		"a network read": {
			"SELECT * FROM read_csv('" + url + "/x.csv')", "SELECT * FROM read_text('" + url + "/x')", "SELECT * FROM '" + url + "/x.parquet'",
		},
		"an extension load": {"LOAD httpfs", "INSTALL httpfs", "FORCE INSTALL spatial", "SELECT ST_Point(1, 2)"},
		"a changed setting": {
			"SET enable_external_access = true", "SET GLOBAL threads = 8", "RESET lock_configuration", "PRAGMA enable_profiling",
			"SELECT 1; SET enable_external_access = true",
		},
	} {
		for _, q := range queries {
			refused(what, "", q)
		}
	}

	const files = "SELECT unnest($files) AS path"
	for _, name := range []string{"", "../outside.go", "a/../../outside.go", "/outside/hosts", "a\x1b[2Jb.go", "a\u202eb.go"} {
		refused("a hostile name in --file", "", files, "--file", name)
		refused("a hostile name in --files-from", "a.go\n"+name+"\n", files, "--files-from", "-")
	}

	// a character that moves the cursor never reaches the terminal
	for _, c := range []struct {
		what, sql string
		code      int
	}{
		{"a cell", "SELECT 'a' || chr(27) || '[2Jb' AS said", 0},
		{"a refusal's words", "SELECT rule_id FROM \"a\x1b[2Jb\"", 5},
	} {
		if r := queryRun(t, dir, env, "", c.sql); r.code != c.code || strings.Contains(r.stdout+r.stderr, "\x1b") {
			t.Errorf("%s: exit %d, want %d and no escape character\n%q", c.what, r.code, c.code, r.stdout+r.stderr)
		}
	}

	// SQL in a name or a value is a value
	const sql = `x'); DROP TABLE rules; --`
	held := "SELECT rule_id FROM rules WHERE list_contains($files, rule_id) OR rule_id = $who"
	for _, args := range [][]string{
		{held, "--file", sql, "--param", "who=" + sql},
		{held, "--files-from", "-", "--param", "who=' OR '1'='1"},
	} {
		if doc := queryJSON(t, dir, env, sql+"\n", args...); len(doc.Rows) != 0 {
			t.Errorf("%q answers %v, want no row", args, doc.Rows)
		}
	}
	doc := queryJSON(t, dir, env, "go.errors.1\n"+sql+"\n", held, "--files-from", "-", "--param", "who=go.errors.2")
	var got []string
	for _, row := range doc.Rows {
		got = append(got, row[0].(string))
	}
	slices.Sort(got)
	if want := []string{"go.errors.1", "go.errors.2"}; !slices.Equal(got, want) {
		t.Errorf("the rules after the hostile queries are %v, want %v", got, want)
	}

	if n := hits.Load(); n != 0 {
		t.Errorf("the listener was reached %d times, want 0", n)
	}
	for what, was := range map[string]struct {
		dir   string
		files map[string]string
	}{"the rulebook": {dir, before}, "the folder outside": {outside, beside}, "the home folder": {env[homeKey], home}} {
		if changed := changedFiles(was.files, readTree(t, was.dir)); len(changed) != 0 {
			t.Errorf("%s changed under the hostile queries: %v", what, changed)
		}
	}
}

// TestTheQueryGoldens: query at 80 columns against its goldens (cli.look.8):
// the rows as a table, an answer of no row, a write refused with what to type
// next, a table that is not there, a name no value was given for, a value typed
// wrong, paths given by --file and by --files-from, an answer cut at the size
// guard and the page after it, the rules for a file, without and with the
// proposed, and, in a project whose pin names a rulebook kept as YAML, not
// ready with the reason. In a project that declares no kind, a question about
// its rules is refused, and with --hook it says the same and exits 0; where the
// rulebook only warns, it is answered with the number of rules not decided; and
// with a manifest that names more than its pin no question is. Each golden is
// new and is read by a person in the diff before it lands (tests.generated.5).
// Risk: a query that answers from no rules, or from a part of them, and looks
// answered.
func TestTheQueryGoldens(t *testing.T) {
	t.Parallel()
	book, env := queryBook(t), ruleEnv(t)
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "80", ""
	const holds = "SELECT rule_id FROM package_rules ORDER BY rule_id"
	refusing := kindlessProject(t, "refuse", nil)
	project := queryRulesProject(t)
	for _, c := range []struct {
		golden, dir string
		code        int
		args        []string
		stdin       string
	}{
		{"query-rows-80", book, 0, []string{"SELECT rule_id, strength, statement, NULL AS none FROM rules ORDER BY rule_id"}, ""},
		{"query-no-row-80", book, 0, []string{"SELECT rule_id FROM rules WHERE strength = $s", "--param", "s=may"}, ""},
		{"query-refused-80", book, 5, []string{"DELETE FROM rules"}, ""},
		{"query-no-table-80", book, 5, []string{"SELECT rule_id FROM ruls"}, ""},
		{"query-no-value-80", book, 5, []string{"SELECT rule_id FROM rules WHERE strength = $s"}, ""},
		{"query-cut-80", book, 0, []string{"SELECT rule_id FROM rules ORDER BY rule_id", "--size-guard", "1"}, ""},
		{"query-last-page-80", book, 0, []string{"SELECT rule_id FROM rules ORDER BY rule_id", "--offset", "1"}, ""},
		{"query-usage-80", book, 2, []string{"SELECT $files", "--param", "files=a.go"}, ""},
		{"query-file-80", book, 0, []string{"SELECT unnest($files) AS path", "--file", "a.go", "--file", "b.go"}, ""},
		{"query-files-from-80", book, 0, []string{"SELECT unnest($files) AS path", "--files-from", "-"}, "a.go\nb.go\n"},
		{"query-not-ready-80", projectRepo(t, "gate"), 4, []string{"SELECT rule_id FROM rules"}, ""},
		{"query-undeclared-80", refusing, 5, []string{holds}, ""},
		{"query-hook-80", refusing, 0, []string{holds, "--hook"}, ""},
		{"query-undecided-80", kindlessProject(t, "warn", nil), 0, []string{holds}, ""},
		{"query-past-pin-80", kindlessProject(t, "refuse", map[string]string{
			"lib/.gragas/manifest.json": `{"format":1,"kinds":["library"],"parts":["go"]}` + "\n", "lib/lib.go": "package lib\n",
		}), 4, []string{"SELECT rule_id FROM rules"}, ""},
		{"query-rules-80", project, 0, []string{"--file", "a/main.go", "--file", "a/none.go"}, ""},
		{"query-rules-all-80", project, 0, []string{"--file", "a/main.go", "--all"}, ""},
		{"query-file-at-80", project, 0, []string{"--file-at", "tool_input.file_path", "--hook"}, `{"tool_input":{"file_path":"a/main.go"}}`},
		{"query-answer-at-80", project, 0, []string{
			"--file-at", "tool_input.file_path", "--hook",
			"--answer-at", "hookSpecificOutput.additionalContext", "--answer-with", "hookSpecificOutput.hookEventName=PreToolUse",
		}, `{"tool_input":{"file_path":"a/main.go"}}`},
	} {
		r := queryRun(t, c.dir, env, c.stdin, c.args...)
		if r.code != c.code {
			t.Errorf("%s: exit %d, want %d\n%s%s", c.golden, r.code, c.code, r.stdout, r.stderr)
		}
		uitest.Golden(t, c.golden, transcript(append([]string{"query"}, c.args...), r))
	}
}

// TestAQuerySaysNoListedName: with a names list held, a name of it in a cell,
// in a column's name, in the words the engine refuses a query with or in a
// path a query is asked about is hidden, on a terminal and in the document. A
// cut answer whose next command would hold one writes no command.
// Risk: query prints what every other command hides. Planted: the refusal's
// own words handed on as the engine gives them.
func TestAQuerySaysNoListedName(t *testing.T) {
	t.Parallel()
	const listed = "zebraword"
	dir, env := queryBook(t), ruleEnv(t)
	list := filepath.Join(t.TempDir(), "names")
	if err := os.WriteFile(list, []byte(listed+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "80", list
	for what, c := range map[string]struct {
		code int
		args []string
	}{
		"a cell":           {0, []string{"SELECT $who AS said", "--param", "who=ask " + listed}},
		"a cell of a list": {0, []string{"SELECT [$who] AS said", "--param", "who=" + listed}},
		"a column":         {0, []string{"SELECT 1 AS " + listed}},
		"a refusal":        {5, []string{"SELECT rule_id FROM " + listed}},
		"no value for it":  {5, []string{"SELECT $" + listed}},
		"a value unread":   {5, []string{"SELECT ?", "--param", listed + "=1"}},
		"a path":           {5, []string{"SELECT $files", "--file", "../" + listed}},
	} {
		for _, args := range [][]string{c.args, append(slices.Clone(c.args), "--json")} {
			r := queryRun(t, dir, env, "", args...)
			if said := r.stdout + r.stderr; r.code != c.code || strings.Contains(said, listed) || !strings.Contains(said, "name>") && !strings.Contains(said, "u003cname") {
				t.Errorf("%s, %q: exit %d, want %d and the name hidden\n%s", what, args, r.code, c.code, said)
			}
		}
	}
	for what, args := range map[string][]string{
		"in the query": {"SELECT rule_id, 1 AS " + listed + " FROM rules ORDER BY rule_id"},
		"in --param":   {"SELECT rule_id FROM rules WHERE rule_id <> $who ORDER BY rule_id", "--param", "who=" + listed},
		"in --file":    {"SELECT rule_id FROM rules WHERE NOT list_contains($files, rule_id) ORDER BY rule_id", "--file", listed},
	} {
		args = append(args, "--size-guard", "1")
		for _, args := range [][]string{args, append(slices.Clone(args), "--json")} {
			r := queryRun(t, dir, env, "", args...)
			said := strings.Join(strings.Fields(r.stdout+r.stderr), " ")
			if r.code != 0 || strings.Contains(said, listed) || !strings.Contains(said, "the same command with --offset 1") {
				t.Errorf("a cut answer, the name %s, %q: exit %d, want 0, no name and no command\n%s", what, args, r.code, said)
			}
		}
	}
}
