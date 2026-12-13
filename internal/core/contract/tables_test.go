package contract

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/ddl"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/port"
)

// TestThePublishedTablesAreHeldByTheirGoldens: the statements of every table in
// each dialect, and the reference queries, are the bytes of the golden files, so
// a column, a key or a CHECK that changes is a diff in review. The files are
// written by -update, and ddl.CheckGoldens then holds the folder to the tables.
// Risk: a table changes and the files are not written again, so the store
// creates tables no review has seen.
func TestThePublishedTablesAreHeldByTheirGoldens(t *testing.T) {
	t.Parallel()
	files, err := ddl.Goldens(Tables())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("testdata/tables", 0o750); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		configtest.Golden(t, "tables/"+name, []byte(content))
	}
	if err := ddl.CheckGoldens(os.DirFS("testdata/tables"), Tables()); err != nil {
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
func guarded() []struct{ table, column, holds string } {
	return []struct{ table, column, holds string }{
		{"dimensions", "when_missing", "'refuse', 'warn', 'nothing'"},
		{"tag_relations", "relation", "'implies'"},
		{"tag_matchers", "matcher_kind", "'path', 'file_present', 'dependency', 'declared'"},
		{"tag_matchers", "matcher_kind", "pattern_regex IS NOT NULL"},
		{"rulebook", "only_row", "only_row = 1"},
		{"rule_sources", "backs", "'statement', 'check'"},
		{"rules", "strength", "IN ("},
		{"rule_sources", "n", "n >= 1"},
		{"exemption_sources", "n", "n >= 1"},
	}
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
	for _, g := range guarded() {
		got, ok := checkOf(Tables(), g.table, g.column)
		if !ok || !strings.Contains(got, g.holds) {
			t.Errorf("%s.%s has CHECK %q, want one holding %q", g.table, g.column, got, g.holds)
		}
	}
	loose := []ddl.Table{{Name: "dimensions", Columns: []ddl.Column{{Name: "when_missing", Type: ddl.Text}}}}
	if got, _ := checkOf(loose, "dimensions", "when_missing"); strings.Contains(got, guarded()[0].holds) {
		t.Errorf("the plant of a column with no CHECK held %q", got)
	}
}

// unique is the unique index of table over exactly columns, and whether it exists.
func unique(tables []ddl.Table, table string, columns ...string) bool {
	for _, tb := range tables {
		for _, ix := range tb.Indexes {
			if tb.Name == table && ix.Unique && slices.Equal(ix.Columns, columns) {
				return true
			}
		}
	}
	return false
}

// checkNamed is the query of the check called name, "" when none is.
func checkNamed(checks []port.TableCheck, name string) string {
	for _, c := range checks {
		if c.Name == name {
			return c.Query
		}
	}
	return ""
}

// TestASourceCitedAtTwoPlacesIsKeptAndACopyWithNoPlaceIsRefused: one source at two
// places of one rule is two rows, because the place is in the UNIQUE; a copy of
// one reference with no place would pass a UNIQUE, since NULLs repeat, so a
// named check query refuses it. Both are held for a rule and for an exemption.
// Risk: the place leaves the UNIQUE and a rule that cites one source twice no
// longer loads, or the check goes and a doubled reference loads clean.
func TestASourceCitedAtTwoPlacesIsKeptAndACopyWithNoPlaceIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		table, check string
		columns      []string
	}{
		{"rule_sources", "a rule cites a source once without a place", []string{"rule_id", "source_id", "backs", "location"}},
		{"exemption_sources", "an exemption cites a source once without a place", []string{"rule_id", "scope_id", "source_id", "location"}},
	} {
		if !unique(Tables(), c.table, c.columns...) {
			t.Errorf("%s has no UNIQUE over %v: one source at two places must be two rows, and no more than one at each", c.table, c.columns)
		}
		q := checkNamed(TableChecks(), c.check)
		if !strings.Contains(q, "FROM "+c.table+" WHERE location IS NULL") || !strings.Contains(q, "HAVING COUNT(*) > 1") {
			t.Errorf("check %q is %q: it must group the references with no location and keep the doubled", c.check, q)
		}
	}
	// A plant that leaves the place out of the UNIQUE, which would refuse the rule with one source at two places.
	planted := []ddl.Table{{Name: "rule_sources", Indexes: []ddl.Index{{Name: "x", Columns: []string{"rule_id", "source_id", "backs"}, Unique: true}}}}
	if unique(planted, "rule_sources", "rule_id", "source_id", "backs", "location") {
		t.Error("the plant with no location in its UNIQUE was taken for the one that holds it")
	}
}

// uncommented are the columns of every []ddl.Column literal in src that carry no
// comment on a line of their own value, and the tables (functions returning a
// ddl.Table) with no doc comment, by name or by position.
func uncommented(t *testing.T, name, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if r := n.Type.Results; r != nil && len(r.List) == 1 && n.Doc == nil {
				if sel, ok := r.List[0].Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Table" {
					out = append(out, "table "+n.Name.Name)
				}
			}
		case *ast.CompositeLit:
			arr, ok := n.Type.(*ast.ArrayType)
			if !ok {
				return true
			}
			if sel, ok := arr.Elt.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Column" {
				return true
			}
			for _, e := range n.Elts {
				first, last := fset.Position(e.Pos()).Line, fset.Position(e.End()).Line
				found := false
				for _, cg := range f.Comments {
					if l := fset.Position(cg.Pos()).Line; l >= first && l <= last {
						found = true
					}
				}
				if !found {
					out = append(out, "column at line "+strconv.Itoa(first))
				}
			}
		}
		return true
	})
	return out
}

// TestEveryTableAndColumnHasAComment: a comment per table and per column is the
// Go comment on its value, until go-sql has a Comment field to move it into
// (D37). The test reads the declaration, and a plant of a column with none and
// of a table with none is found as well.
// Risk: a column is added with no word on what it holds, and the published
// schema says nothing of it.
func TestEveryTableAndColumnHasAComment(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("tables.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := uncommented(t, "tables.go", string(src)); len(got) != 0 {
		t.Errorf("no comment on: %v", got)
	}
	plant := "package p\nimport \"github.com/birdtable/go-sql/ddl\"\nfunc bare() ddl.Table {\n\treturn ddl.Table{Columns: []ddl.Column{\n\t\t{Name: \"a\"}, // said\n\t\t{Name: \"b\"},\n\t}}\n}\n"
	if got := uncommented(t, "plant.go", plant); len(got) != 2 {
		t.Errorf("the plant has a table and a column with no comment, found %v", got)
	}
}
