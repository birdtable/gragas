package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// queryProject is a project that pins the rulebook kept as tables in its
// folder book, and a function that runs gragas in one of its folders. Rule
// go.a.1 is scoped by two kinds, go.a.2 has no scope and go.a.3 is scoped by
// one kind; the packages a, b and c each declare another kind. A part and a kind
// are what a manifest declares, so no tag here has a matcher.
func queryProject(t *testing.T) (string, func(folder string, args ...string) (int, string)) {
	t.Helper()
	dir, _, run := queryProjectOver(t)
	return dir, run
}

// queryProjectOver is queryProject with the config its runs take.
func queryProjectOver(t *testing.T) (string, config.Config, func(folder string, args ...string) (int, string)) {
	t.Helper()
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := testenv.TempDir(t)
	run := func(folder string, args ...string) (int, string) {
		t.Helper()
		// The store main wires: it knows the project's tables too.
		return ranOver(t.Context(), t, cfg, filepath.Join(dir, folder), hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), args...)
	}
	if err := os.Mkdir(filepath.Join(dir, "book"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	if code, said := run("book", "init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"); code != 0 {
		t.Fatalf("init: exit %d\n%s", code, said)
	}
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	writeFiles(t, dir, map[string]string{
		"book/tags.jsonl": lines(`{"description":"d","dimension_id":"kind","tag_id":"kind.cli"}`, `{"description":"d","dimension_id":"kind","tag_id":"kind.library"}`,
			`{"description":"d","dimension_id":"kind","tag_id":"kind.server"}`, `{"description":"d","dimension_id":"part","tag_id":"go"}`,
			`{"description":"d","dimension_id":"layer","tag_id":"base"}`, `{"description":"d","dimension_id":"concern","tag_id":"go.a"}`),
		"book/tag_relations.jsonl": lines(`{"related_tag_id":"base","relation":"implies","tag_id":"go"}`, `{"related_tag_id":"go","relation":"implies","tag_id":"go.a"}`),
		"book/rules.jsonl": lines(`{"rule_id":"go.a.1","statement":"Say why.","strength":"must","status":"active","origin":"authored"}`,
			`{"rule_id":"go.a.2","statement":"Say how.","strength":"should","status":"active","origin":"authored"}`,
			`{"rule_id":"go.a.3","statement":"Say when.","strength":"must","status":"active","origin":"authored"}`),
		"book/sources.jsonl": lines(`{"source_id":"s1","kind":"guide","title":"t","locator":"https://example.test/guide"}`),
		"book/rule_sources.jsonl": lines(`{"rule_id":"go.a.1","source_id":"s1","backs":"statement","n":1}`, `{"rule_id":"go.a.2","source_id":"s1","backs":"statement","n":1}`,
			`{"rule_id":"go.a.3","source_id":"s1","backs":"statement","n":1}`),
		"book/scopes.jsonl": lines(`{"description":"d","scope_id":"command"}`, `{"description":"d","scope_id":"command-or-library"}`),
		"book/scope_tags.jsonl": lines(`{"is_excluded":false,"scope_id":"command","tag_id":"kind.cli"}`, `{"is_excluded":false,"scope_id":"command-or-library","tag_id":"kind.cli"}`,
			`{"is_excluded":false,"scope_id":"command-or-library","tag_id":"kind.library"}`),
		"book/rule_scopes.jsonl": lines(`{"rule_id":"go.a.1","scope_id":"command-or-library"}`, `{"rule_id":"go.a.3","scope_id":"command"}`),

		".gragas/pin.json":        onePin(`"name":"my-rules","source":"book"`, `"kind:cli","kind:library","kind:server","part:go"`),
		"a/.gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"b/.gragas/manifest.json": `{"format":1,"kinds":["library"],"parts":["go"]}` + "\n",
		"c/.gragas/manifest.json": `{"format":1,"kinds":["server"],"parts":["go"]}` + "\n",
		"a/main.go":               "package main\n",
		"b/lib.go":                "package b\n",
		"c/serve.go":              "package c\n",
	})
	// The facts are of the files HEAD holds, so the project is committed.
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a project"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	return dir, cfg, run
}

// TestTheSchemaNamesWhatTheStoreHolds: the tables and views that schema names
// are those of the store a query is answered from, in a project all of them,
// and in a rulebook's folder those it says are from the rulebook.
// Risk: a view that answers which rules apply is there and schema never names
// it, or one is offered where no query can read it.
func TestTheSchemaNamesWhatTheStoreHolds(t *testing.T) {
	t.Parallel()
	_, run := queryProject(t)
	code, said := run(".", "schema", "--json")
	type named struct{ Name, From string }
	var doc struct{ Tables, Views []named }
	if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil || len(doc.Views) == 0 {
		t.Fatalf("schema: exit %d, %v, want one document with views\n%s", code, err, said)
	}
	for folder, from := range map[string][]string{".": {"rulebook", "project"}, "book": {"rulebook"}} {
		var want, got []string
		for _, n := range slices.Concat(doc.Tables, doc.Views) {
			if slices.Contains(from, n.From) {
				want = append(want, n.Name)
			}
		}
		code, said := run(folder, "query", "SELECT table_name FROM information_schema.tables", "--json")
		var held struct{ Rows [][]string }
		if err := json.Unmarshal([]byte(said), &held); code != 0 || err != nil {
			t.Fatalf("%s: the store's names: exit %d, %v\n%s", folder, code, err, said)
		}
		for _, r := range held.Rows {
			got = append(got, r[0])
		}
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: the store holds %q, want what schema names, %q", folder, got, want)
		}
	}
}

// TestEveryTableAndColumnOfTheSchemaAnswersAQuery: in a project, a query of
// each table that schema lists, by each column it lists for it, is answered.
// Risk: schema lists a table or a column that no query can name.
func TestEveryTableAndColumnOfTheSchemaAnswersAQuery(t *testing.T) {
	t.Parallel()
	_, run := queryProject(t)
	code, said := run(".", "schema", "--json")
	var doc struct {
		Tables []struct {
			Name    string
			Columns []struct{ Name string }
		}
	}
	if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil || len(doc.Tables) == 0 {
		t.Fatalf("schema: exit %d, %v, want one document with tables\n%s", code, err, said)
	}
	// one query of them all, since each query loads the rulebook
	var asked []string
	for _, table := range doc.Tables {
		var columns []string
		for _, c := range table.Columns {
			columns = append(columns, `t."`+c.Name+`"`)
		}
		asked = append(asked, "(SELECT count(*) FROM (SELECT "+strings.Join(columns, ", ")+` FROM "`+table.Name+`" t))`)
	}
	if code, said := run(".", "query", "SELECT "+strings.Join(asked, " + ")+" AS n", "--json"); code != 0 {
		t.Errorf("a query of every table and column: exit %d, want 0\n%s", code, said)
	}
}

// TestAProjectsQuerySaysWhichRulesApplyToAFile: in a project that pins a
// rulebook kept as tables, a query of $files says for each file which rules
// apply: a rule scoped by two kinds in a package of either, a rule with no
// scope in every package, and a rule of one kind in that kind's alone. A path
// is typed from the working folder, and --param narrows the answer by its
// value. Nothing of the project is written.
// Risk: a file is told the rules of another, or a rule that applies to it is
// left out.
func TestAProjectsQuerySaysWhichRulesApplyToAFile(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	const applies = `SELECT w.path, w.rule_id FROM (SELECT path, rule_id FROM file_rules
UNION SELECT f.path, p.rule_id FROM package_rules p JOIN files f USING (package_id)) w JOIN rules r USING (rule_id)
WHERE list_contains($files, w.path) AND (r.strength = $s OR $s = 'any') ORDER BY 1, 2`
	before := projectPaths(t, dir)
	for _, c := range []struct {
		name, folder string
		args         []string
		want         []string
	}{
		{"every package", ".", []string{"--file", "a/main.go", "--file", "b/lib.go", "--file", "c/serve.go", "--param", "s=any"},
			[]string{"a/main.go go.a.1", "a/main.go go.a.2", "a/main.go go.a.3", "b/lib.go go.a.1", "b/lib.go go.a.2", "c/serve.go go.a.2"}},
		{"from a folder below", "a", []string{"--file", "main.go", "--file", "../c/serve.go", "--param", "s=any"},
			[]string{"a/main.go go.a.1", "a/main.go go.a.2", "a/main.go go.a.3", "c/serve.go go.a.2"}},
		{"narrowed by a value", ".", []string{"--file", "a/main.go", "--param", "s=should"}, []string{"a/main.go go.a.2"}},
		{"a file not there yet, by its path alone", "a", []string{"--file", "none.go", "--param", "s=any"},
			[]string{"a/none.go go.a.1", "a/none.go go.a.2", "a/none.go go.a.3"}},
	} {
		code, said := run(c.folder, append([]string{"query", applies, "--json"}, c.args...)...)
		var doc struct {
			Word string
			Rows [][]any
		}
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil || doc.Word != "done" {
			t.Errorf("%s: exit %d, %v, want one document that ends done\n%s", c.name, code, err, said)
			continue
		}
		got := []string{}
		for _, r := range doc.Rows {
			got = append(got, strings.TrimSpace(fmt.Sprintln(r...)))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if after := projectPaths(t, dir); !slices.Equal(after, before) {
		t.Errorf("the project's files after the queries = %q, want %q", after, before)
	}
}

// TestAQueryOfAFileNotThereSaysSoOnce: the rules of a path with no file are
// answered with one line that names it as typed, in a hook's document too, and
// a file that is there gets none. Risk: a mistyped path read as a new file
// with nobody told.
func TestAQueryOfAFileNotThereSaysSoOnce(t *testing.T) {
	t.Parallel()
	_, run := queryProject(t)
	const note = "not there yet, answered by the path alone: none.go"
	for name, args := range map[string][]string{
		"plain":  {"query", "rules-for-files", "--file", "main.go", "--file", "none.go", "--file", "none.go"},
		"a hook": {"query", "rules-for-files", "--file", "none.go", "--hook", "--answer-at", "a.b"},
	} {
		code, said := run("a", args...)
		if code != 0 || strings.Count(said, note) != 1 || strings.Contains(said, "main.go, none.go") {
			t.Errorf("%s: exit %d, want the note once\n%s", name, code, said)
		}
	}
	if code, said := run("a", "query", "rules-for-files", "--file", "main.go"); code != 0 || strings.Contains(said, "not there yet") {
		t.Errorf("a file that is there: exit %d\n%s", code, said)
	}
}
