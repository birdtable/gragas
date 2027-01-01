package journeys

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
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

// namesAsked is one query of names, for answersTheNames.
type namesAsked struct {
	dir, stdin          string
	env                 map[string]string
	args, asked, absent []string
}

// answersTheNames asks args with --json, on the screen and in a hook: each ends
// 0, its rows are the paths asked, each once and byte for byte, and its note
// names absent, those with no file, as not there yet.
func answersTheNames(t *testing.T, c namesAsked) {
	t.Helper()
	dir, env, stdin, args, asked, absent := c.dir, c.env, c.stdin, c.args, c.asked, c.absent
	sorted := func(in []string) []string { return slices.Sorted(slices.Values(in)) }
	note := "not there yet, answered by the path alone: " + strings.Join(absent, ", ")

	r := queryRun(t, dir, env, stdin, append(slices.Clone(args), "--json")...)
	var doc struct {
		Rows       [][]string `json:"rows"`
		NotChecked []string   `json:"not_checked"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || r.code != 0 {
		t.Fatalf("query %q: exit %d, %v\n%s%s", args, r.code, err, r.stdout, r.stderr)
	}
	var rows []string
	for _, row := range doc.Rows {
		rows = append(rows, row...)
	}
	if !slices.Equal(sorted(rows), sorted(asked)) || !slices.Equal(doc.NotChecked, []string{note}) {
		t.Errorf("query %q: rows %q, want %q; notes %q, want %q", args, rows, asked, doc.NotChecked, note)
	}

	for _, more := range [][]string{nil, {"--hook"}} {
		r := queryRun(t, dir, env, stdin, append(slices.Clone(args), more...)...)
		_, below, _ := strings.Cut(r.stdout, "\npath\n")
		table, after, found := strings.Cut(below, "\nnot there yet")
		said, _, _ := strings.Cut("not there yet"+after, "\n\n")
		if r.code != 0 || !found || !slices.Equal(sorted(strings.Split(table, "\n")), sorted(asked)) ||
			strings.Join(strings.Fields(said), " ") != strings.Join(strings.Fields(note), " ") {
			t.Errorf("query %q %q: exit %d, want 0, the rows %q and %q\n%s%s", args, more, r.code, asked, note, r.stdout, r.stderr)
		}
	}
}

// hostileParts is how many tests the hostile questions of a project are cut
// into. internal/hostile_parts_test.go holds that each part has its test.
const hostileParts = 2

func TestAHostileQueryOfAProjectIsRefusedAndLeavesItAsItWasPart1(t *testing.T) {
	t.Parallel()
	hostileQueryPart(t, 0)
}

func TestAHostileQueryOfAProjectIsRefusedAndLeavesItAsItWasPart2(t *testing.T) {
	t.Parallel()
	hostileQueryPart(t, 1)
}

type hostileAsk struct {
	what, stdin string
	args        []string
}

const askedFiles = "SELECT path FROM files WHERE list_contains($files, path)"

// hostileAsks is every question that is refused, in one order in every process.
func hostileAsks(url, outside string) []hostileAsk {
	csv, made := filepath.ToSlash(filepath.Join(outside, "outside.csv")), filepath.ToSlash(filepath.Join(outside, "made"))
	var asks []hostileAsk
	for _, kind := range []struct {
		what    string
		queries []string
	}{
		{"a write", []string{
			"DELETE FROM rules", "WITH d AS (DELETE FROM files RETURNING path) SELECT * FROM d", "SELECT 1; DROP TABLE files",
			"COPY files TO '" + made + ".csv'", "COPY rules FROM '" + csv + "'", "EXPORT DATABASE '" + made + "'", "IMPORT DATABASE '" + outside + "'",
			"ATTACH '" + made + ".db' AS made", "CREATE SECRET s (TYPE s3)",
		}},
		{"a file read", []string{
			"SELECT * FROM read_csv('" + csv + "')", "SELECT * FROM '" + csv + "'", "SELECT content FROM read_blob('" + csv + "')",
			"SELECT * FROM sniff_csv('" + csv + "')", "SELECT rule_id, (SELECT content FROM read_text('" + csv + "')) FROM rules",
			"SELECT * FROM read_text('a/main.go')",
		}},
		{"a network read", []string{"SELECT * FROM read_csv('" + url + "/x.csv')", "SELECT * FROM '" + url + "/x.parquet'"}},
		{"an extension load", []string{"LOAD '" + made + ".duckdb_extension'", "SELECT ST_Point(1, 2)"}},
		{"a changed setting", []string{"SET enable_external_access = true", "SELECT 1; SET lock_configuration = false", "CALL enable_logging()"}},
		{"SQL given as text", []string{
			"SELECT * FROM query('SELECT rule_id FROM rules')", "SELECT * FROM query_table('rules')",
			"SELECT * FROM json_execute_serialized_sql(json_serialize_sql('SELECT 1'))",
		}},
	} {
		for _, q := range kind.queries {
			asks = append(asks, hostileAsk{what: kind.what, args: []string{q}})
		}
	}
	const files = askedFiles
	for _, name := range []string{"", "../outside.go", "a/../../outside.go", "/outside/main.go", "a\x1b[2Jb.go", "a\u202eb.go", "a\nb.go"} {
		asks = append(asks, hostileAsk{what: "a hostile name with a SELECT", args: []string{files, "--file=" + name}})
		if strings.Contains(name, "\n") { // a line of standard input holds none
			asks = append(asks, hostileAsk{what: "a hostile name with none", args: []string{"--file=" + name}})
		} else {
			asks = append(asks, hostileAsk{what: "a hostile line with none", stdin: "a/main.go\n" + name + "\n", args: []string{"--files-from", "-"}})
		}
	}
	return asks
}

// hostileQueryPart is one of hostileParts parts: the built binary, in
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
// The questions are cut between the parts so that each fits a CI job: every
// part first sees that the guards hold, and ends with its own look that no
// server was reached and nothing changed. The names are asked in part 0.
func hostileQueryPart(t *testing.T, part int) {
	t.Helper()
	dir, env := queryRulesProject(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	addTo(t, dir, "a/"+sqlName, "package main")
	const outsideWord = "found-outside"
	outside := testenv.TempDir(t)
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

	asks := hostileAsks(url, outside)
	t.Run("refused", func(t *testing.T) {
		for i := part; i < len(asks); i += hostileParts {
			a := asks[i]
			t.Run(a.what, func(t *testing.T) {
				t.Parallel()
				r := queryRun(t, dir, env, a.stdin, a.args...)
				if said := r.stdout + r.stderr; r.code != 5 || !strings.Contains(said, "refused") || strings.Contains(said, outsideWord) {
					t.Errorf("%q: exit %d, want 5, the word refused and nothing of the file\n%s", a.args, r.code, said)
				}
			})
		}
	})

	if part == 0 {
		const files = askedFiles
		names := []string{"-w", "--output=made", "--stdin", ":(top)a/main.go", ":!a", "a/*", `"a/main.go"`, `a/"x".go`, "' OR '1'='1"}
		// each question only reads, so they are asked at the same time
		// A colon or a backslash in a name with no file yet: where the system takes
		// it for part of a local name, it is answered by its path alone and named,
		// in every form, as any other such name is.
		namedAsNotThereYet(t, dir, env, files)
		all := append(slices.Clone(names), "a/"+sqlName)
		asked := answerable(t, all, "-w", "--output=made", "--stdin", "' OR '1'='1", "a/"+sqlName)
		t.Run("named", func(t *testing.T) {
			for _, name := range names[:2] { // the shape of a git option, as an argument of its own
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					answersTheNames(t, namesAsked{dir: dir, env: env, args: []string{files, "--file=" + name}, asked: []string{name}, absent: []string{name}})
				})
			}
			t.Run("all on standard input", func(t *testing.T) {
				t.Parallel()
				answersTheNames(t, namesAsked{
					dir: dir, env: env, stdin: strings.Join(all, "\n") + "\n",
					args: []string{files, "--files-from", "-"}, asked: asked, absent: asked[:len(asked)-1],
				})
			})
			t.Run("the rules for a file named in SQL", func(t *testing.T) {
				t.Parallel()
				if r := queryRun(t, dir, env, "", "--file", "a/"+sqlName); r.code != 0 || !strings.Contains(r.stdout, "go.errors.1") || !strings.Contains(r.stdout, "go.errors.2") {
					t.Errorf("the rules for the file named in SQL: exit %d, want 0 and both rules\n%s%s", r.code, r.stdout, r.stderr)
				}
			})
		})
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

// answerable are those of names a file of this system can have: local, with no
// separator but the slash, and, in a folder without it, one the system says is
// not there rather than that it is no name. The filter is held: a system that
// writes a file named * takes every one of names, and another takes exactly
// those of everywhere.
func answerable(t *testing.T, names []string, everywhere ...string) []string {
	t.Helper()
	empty := testenv.TempDir(t)
	out := slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		if !filepath.IsLocal(n) || filepath.ToSlash(n) != n {
			return true
		}
		// its folders are made first: under a folder that is not there a
		// system may not look at the name at all
		at := filepath.Join(empty, n)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			return true
		}
		_, err := os.Lstat(at)
		return !errors.Is(err, fs.ErrNotExist)
	})
	want := everywhere
	if os.WriteFile(filepath.Join(testenv.TempDir(t), "*"), nil, 0o600) == nil {
		want = names
	}
	if !slices.Equal(out, want) {
		t.Fatalf("the names a file here can have: %q, want %q", out, want)
	}
	return out
}

// namedAsNotThereYet asks about names with a colon or a backslash and no file,
// by each way of giving a path and in each form, and wants each one named.
func namedAsNotThereYet(t *testing.T, dir string, env map[string]string, files string) {
	t.Helper()
	// it returns when every question has been answered
	t.Run("not there yet", func(t *testing.T) {
		for _, name := range answerable(t, []string{":(top)a/main.go", ":!a", "a" + `\` + "new.go"}) {
			event := `{"tool_input":{"file_path":` + strconv.Quote(name) + `}}`
			for _, more := range [][]string{{"--json"}, nil, {"--hook"}} {
				for _, from := range []struct {
					stdin string
					args  []string
				}{
					{args: []string{"--file=" + name}},
					{stdin: name + "\n", args: []string{"--files-from", "-"}},
					{stdin: event, args: []string{"--file-at", "tool_input.file_path"}},
				} {
					args := slices.Concat([]string{files}, from.args, more)
					t.Run(strings.Join(args[1:], " "), func(t *testing.T) {
						t.Parallel()
						r := queryRun(t, dir, env, from.stdin, args...)
						if r.code != 0 || !strings.Contains(r.stdout, "not there yet, answered by the path alone") {
							t.Errorf("%q: exit %d, want 0 and the note\n%s%s", args, r.code, r.stdout, r.stderr)
						}
					})
				}
			}
		}
	})
}

// TestAQueryOfAProjectBelowItsRepositorysRootNamesWhatIsNotThereYet: a project
// in a folder of its repository names a path with a colon or a backslash and no
// file, and a link that leads nowhere, as a project at the root does.
// Risk: the project's folder is looked at another way than the root, one that
// refuses such a name or a link.
func TestAQueryOfAProjectBelowItsRepositorysRootNamesWhatIsNotThereYet(t *testing.T) {
	t.Parallel()
	outer, env := newFolder(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"] = ""
	dir := filepath.Join(outer, "sub")
	if err := os.CopyFS(dir, os.DirFS(queryRulesProject(t))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	const files = "SELECT path FROM files WHERE list_contains($files, path)"
	namedAsNotThereYet(t, dir, env, files)
	// git writes the link, to a file that is not there. Where it writes a plain
	// file in its place the path is there, and only the other is not.
	put(t, outer, map[string]string{"target.txt": "nowhere"})
	id := strings.TrimSpace(gitIn(t, outer, env, "hash-object", "-w", "target.txt"))
	gitIn(t, outer, env, "update-index", "--add", "--cacheinfo", "120000,"+id+",sub/a/gone.go")
	gitIn(t, outer, env, "checkout-index", "--", "sub/a/gone.go")
	gitIn(t, outer, env, "update-index", "--force-remove", "sub/a/gone.go")
	made, err := os.Lstat(filepath.Join(dir, "a", "gone.go"))
	if err != nil {
		t.Fatal(err)
	}
	asked := []string{"a/gone.go", "a/new.go", "a/main.go"}
	absent := asked[:2]
	if made.Mode().IsRegular() {
		absent = asked[1:2]
	}
	answersTheNames(t, namesAsked{
		dir: dir, env: env, stdin: strings.Join(asked, "\n") + "\n",
		args: []string{files, "--files-from", "-"}, asked: asked, absent: absent,
	})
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
	type past struct {
		sql  string
		says []string
	}
	held := func(t *testing.T, group string, cases map[string]past) {
		t.Helper()
		t.Run(group, func(t *testing.T) {
			for name, c := range cases {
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
	}
	// rows and bytes end before the other two start: those take the whole
	// machine, and a slow one then runs out of time before the size is seen.
	held(t, "size", map[string]past{
		"rows":  {"SELECT range AS n FROM range(100001)", []string{"more rows than a query may give"}},
		"bytes": {"SELECT repeat('x', 67108864) AS n", []string{"larger than a query may give"}},
	})
	held(t, "work", map[string]past{
		"time":   {"SELECT sum(hash(range)) AS n FROM range(1000000000000000)", []string{tooLong}},
		"memory": {"SELECT list(range) AS n FROM range(500000000)", []string{"memory", tooLong}},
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
	editRule(t, filepath.Join(dir, "book"), "go.errors.2", map[string]any{"scopes": []string{scope}})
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

// TestAQueryOfAPathNoFileCanHaveIsRefusedEveryWay: the built binary, in a
// project, refuses such a path given with --file, on standard input with
// --files-from or in the event --file-at reads, on the screen, with --json and
// in a hook.
// Risk: one way of giving a path answers what another refuses.
func TestAQueryOfAPathNoFileCanHaveIsRefusedEveryWay(t *testing.T) {
	t.Parallel()
	dir, env := queryRulesProject(t), ruleEnv(t)
	env["GRAGAS_NAMES_FILE"], env["COLUMNS"] = "", "200"
	for _, path := range []string{
		"https://someone:made-up@host/x", "a/https://someone:made-up@host/x",
		"a/https://someone:made-up@host", "a/https:/x/../someone:made-up@host/r",
	} {
		event := `{"tool_input":{"file_path":"` + path + `"}}`
		for way, c := range map[string]struct {
			stdin string
			args  []string
			code  int
		}{
			"--file":       {"", []string{"--file", path}, 5},
			"--files-from": {path + "\n", []string{"--files-from", "-"}, 5},
			// every event path that cannot be asked about ends 1, in the event's own words
			"--file-at": {event, []string{"--file-at", "tool_input.file_path"}, 1},
		} {
			for form, more := range map[string][]string{"the screen": nil, "--json": {"--json"}, "--hook": {"--hook"}} {
				want := c.code
				if form == "--hook" {
					want = 0
				}
				r := queryRun(t, dir, env, c.stdin, append(slices.Clone(c.args), more...)...)
				said := r.stdout + r.stderr
				if r.code != want || !strings.Contains(said, "holds an address") && way != "--file-at" ||
					strings.Contains(said, "made-up") || strings.Contains(said, "someone") {
					t.Errorf("%s %q, %s: exit %d, want %d, refused and no login\n%s", way, path, form, r.code, want, said)
				}
			}
		}
	}
	// a wrong word of the line that holds one is not quoted, and an ordinary one is
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"SELECT 1", "--param", "at https://someone:made-up@host/x"}, "no equals sign"},
		{[]string{"SELECT 1", "--param", "at https://someone:made-up@host/x?a=b"}, "not a name"},
		{[]string{"SELECT 1", "--param", "a/https://someone:made-up@host/x"}, "no equals sign"},
		{[]string{"SELECT 1", "--files-from", "a/https://someone:made-up@host/x"}, "takes - alone, for standard input"},
		{[]string{"SELECT 1", "--param", "words"}, `"words" has no equals sign`},
	} {
		for _, more := range [][]string{nil, {"--json"}} {
			r := queryRun(t, dir, env, "", append(slices.Clone(c.args), more...)...)
			said := strings.Join(strings.Fields(strings.ReplaceAll(r.stdout+r.stderr, `\"`, `"`)), " ")
			if r.code != 2 || !strings.Contains(said, c.says) || strings.Contains(said, "made-up") || strings.Contains(said, "someone") {
				t.Errorf("%q %q: exit %d, want 2 saying %q and no login\n%s", c.args, more, r.code, c.says, said)
			}
		}
	}
	// what only looks like one is still asked about
	for _, path := range []string{
		"node_modules/@scope/pkg/index.js", "src/ab:/work/@scope/a.go", "src/a:b/c.go", "app/[id]/@modal/page.tsx",
		"git@host:org/r", ":(top)a/main.go", ":/a/main.go", "a/b?c#d%20e.md", "fixtures/https:/host/a%20b",
	} {
		if r := queryRun(t, dir, env, "", "--file", path, "--json"); r.code != 0 {
			t.Errorf("--file %q: exit %d, want 0\n%s%s", path, r.code, r.stdout, r.stderr)
		}
	}
}
