package contract

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/ddl"
)

// goldenDir, as a folder of the package, is where the rendered tables are held, under the package.
const goldenDir = "testdata/tables"

// TestThePublishedTablesAreHeldByTheirGoldens: the statements of every table in
// each dialect, and the reference queries, are the bytes of the golden files, so
// a column, a key or a CHECK that changes is a diff in review.
// Risk: a table changes and the files are not written again, so the store
// creates tables no review has seen.
func TestThePublishedTablesAreHeldByTheirGoldens(t *testing.T) {
	t.Parallel()
	if f := flag.Lookup("update"); f != nil && f.Value.String() == "true" {
		files, err := ddl.Goldens(Tables())
		if err != nil {
			t.Fatal(err)
		}
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(goldenDir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := ddl.CheckGoldens(os.DirFS(goldenDir), Tables()); err != nil {
		t.Error(err)
	}
}

// reserved are the words DuckDB reserves for a name or a type
// (duckdb_keywords(), the categories reserved and type_function).
func reserved() map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(`all analyse analyze and any array as asc asymmetric both case cast check
	collate column constraint create default deferrable desc describe distinct do else end except
	false fetch for foreign from group having in initially intersect into lambda lateral leading
	limit not null offset on only or order pivot pivot_longer pivot_wider placing primary qualify
	references returning select show some summarize symmetric table then to trailing true union
	unique unpivot using variadic when where window with
	anti asof at authorization binary by collation columns concurrently cross freeze full generated
	glob ilike inner is isnull join left like map natural notnull outer overlaps positional right
	semi similar struct tablesample try_cast tuple unpack verbose`) {
		m[w] = true
	}
	return m
}

// reservedNames are the tables and columns of tables that DuckDB reserves,
// each as table or table.column.
func reservedNames(tables []ddl.Table) []string {
	words := reserved()
	var out []string
	for _, tb := range tables {
		if words[tb.Name] {
			out = append(out, tb.Name)
		}
		for _, c := range tb.Columns {
			if words[c.Name] {
				out = append(out, tb.Name+"."+c.Name)
			}
		}
	}
	slices.Sort(out)
	return out
}

// TestNoTableOrColumnIsNamedByAReservedWord: D37, a name that needs quoting is
// one more thing a query written by hand gets wrong. The test reads the data,
// not SQL text.
// Risk: a column called where, order or group is added, and every query that
// names it must be quoted, or fails at the first writer who forgets.
func TestNoTableOrColumnIsNamedByAReservedWord(t *testing.T) {
	t.Parallel()
	if got := reservedNames(Tables()); len(got) != 0 {
		t.Errorf("the tables name %v, which DuckDB reserves", got)
	}
	planted := []ddl.Table{{Name: "planted", Columns: []ddl.Column{{Name: "where", Type: ddl.Text}}}}
	if got := reservedNames(planted); !slices.Equal(got, []string{"planted.where"}) {
		t.Errorf("a column named where was found as %v, want planted.where", got)
	}
}

// tablesRead are the tables a check's query names, in the order it names them:
// the word after each FROM or JOIN.
func tablesRead(query string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?:FROM|JOIN) ([a-z_]+)`).FindAllStringSubmatch(query, -1) {
		out = append(out, m[1])
	}
	return out
}

// declared are the names of the published tables.
func declared() []string {
	var out []string
	for _, tb := range Tables() {
		out = append(out, tb.Name)
	}
	return out
}

// TestEachTableCheckReadsOnlyTablesThatAreDeclared: a check is data over the
// tables, so a table it names that no value declares is a check that fails at
// load. Each has a name, a comment, and a query that returns rows, ending in ;.
// Risk: a table is renamed and a check keeps the old name, which the store
// finds at its first load.
func TestEachTableCheckReadsOnlyTablesThatAreDeclared(t *testing.T) {
	t.Parallel()
	for _, c := range TableChecks() {
		if c.Name == "" || c.Comment == "" || !strings.HasPrefix(c.Query, "SELECT ") || !strings.HasSuffix(c.Query, ";") {
			t.Errorf("check %q lacks a name, a comment or a SELECT ending in ;", c.Name)
		}
		for _, name := range tablesRead(c.Query) {
			if !slices.Contains(declared(), name) {
				t.Errorf("check %q reads %s, which no table declares", c.Name, name)
			}
		}
	}
	if got := tablesRead(`SELECT x FROM ghosts AS g JOIN tags AS t ON t.tag_id = g.tag_id;`); !slices.Equal(got, []string{"ghosts", "tags"}) || slices.Contains(declared(), got[0]) {
		t.Errorf("the plant reads %v, want ghosts, which no table declares", got)
	}
}

// guarded are the CHECKs that hold a rule of the contract rather than a
// shape: each is the column that carries one and a word its text must hold, so
// a CHECK that is dropped or loosened is a red line here before it is a diff
// of the goldens.
var guarded = []struct{ table, column, holds string }{
	{"dimensions", "when_missing", "'refuse', 'warn', 'nothing'"},
	{"tag_relations", "relation", "'implies'"},
	{"tag_matchers", "matcher_kind", "'path', 'file_present', 'dependency', 'declared'"},
	{"tag_matchers", "matcher_kind", "pattern_regex IS NOT NULL"},
	{"rulebook", "only_row", "only_row = 1"},
	{"rule_sources", "backs", "'statement', 'check'"},
	{"rules", "strength", "IN ("},
}

// checkOf is the CHECK of a column of a table, and whether the column exists.
func checkOf(tables []ddl.Table, table, column string) (string, bool) {
	for _, tb := range tables {
		for _, c := range tb.Columns {
			if tb.Name == table && c.Name == column {
				return c.Check, true
			}
		}
	}
	return "", false
}

// TestEachRuleOfTheContractIsHeldByACheck: the enums and the one-row table
// are CHECKs of their column, not the loader's care.
// Risk: a CHECK is dropped, and a table of a value no reader knows loads clean.
func TestEachRuleOfTheContractIsHeldByACheck(t *testing.T) {
	t.Parallel()
	for _, g := range guarded {
		got, ok := checkOf(Tables(), g.table, g.column)
		if !ok || !strings.Contains(got, g.holds) {
			t.Errorf("%s.%s has CHECK %q, want one holding %q", g.table, g.column, got, g.holds)
		}
	}
	loose := []ddl.Table{{Name: "dimensions", Columns: []ddl.Column{{Name: "when_missing", Type: ddl.Text}}}}
	if got, _ := checkOf(loose, "dimensions", "when_missing"); strings.Contains(got, guarded[0].holds) {
		t.Errorf("the plant of a column with no CHECK held %q", got)
	}
}
