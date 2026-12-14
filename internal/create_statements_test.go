package internal

// One place writes a table (gate/shared.yaml, table-declaration): the contract
// context declares each as a go-sql ddl.Table, and go-sql renders it. A second
// implementation is a CREATE TABLE or CREATE VIEW written out as text in Go
// code that is not a test, so the strings are counted per file, and the list
// of the files that still hold some only falls: a file leaves it when its
// strings are gone, a count is lowered when one goes, and neither is raised.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// createText is a CREATE of a table or a view, as the statement opens.
var createText = regexp.MustCompile(`(?i)\bCREATE\s+(?:OR\s+REPLACE\s+)?(?:TEMP(?:ORARY)?\s+)?(TABLE|VIEW)\b`)

// createStillStanding is each file of non-test Go code that holds CREATE TABLE
// or CREATE VIEW text, by kind, with how many. All of it is internal/host/store's,
// the code the store adapter replaces. The 18 table strings
// fall when the store adapter replaces that code and renders its tables
// from contract.Tables(); the 8 view strings fall with the views of the
// rulebook, which the next change moves to the adapter.
func createStillStanding() map[string]int {
	return map[string]int{
		"internal/host/store/schema.go tables": 16, // fall in the store adapter, which renders contract.Tables()
		"internal/host/store/store.go tables":  2,  // the rules table and the words table: fall in the store adapter
		"internal/host/store/schema.go views":  8,  // fall with the views of the rulebook
	}
}

// createCounts reads each non-test .go file under root and counts the CREATE
// TABLE and CREATE VIEW statements its string literals hold, by slash path.
func createCounts(t *testing.T, root string) map[string]int {
	t.Helper()
	out := map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "testdata", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		tables, views := createIn(t, path)
		if tables > 0 {
			out[filepath.ToSlash(rel)+" tables"] = tables
		}
		if views > 0 {
			out[filepath.ToSlash(rel)+" views"] = views
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// createIn counts the statements in the string literals of one file.
func createIn(t *testing.T, path string) (tables, views int) {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return createInSource(t, path, string(src))
}

func createInSource(t *testing.T, name, src string) (tables, views int) {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	ast.Inspect(f, func(node ast.Node) bool {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, m := range createText.FindAllStringSubmatch(s, -1) {
			if strings.EqualFold(m[1], "VIEW") {
				views++
			} else {
				tables++
			}
		}
		return true
	})
	return tables, views
}

// TestNoCreateStatementIsWrittenOutsideTheContractContext holds the one
// declaration of the tables: the CREATE TABLE and CREATE VIEW text of non-test
// Go code is the list createStillStanding and no more, and the list is not
// longer than what stands.
// Risk: a second copy of a published table is written as a string, and the
// two drift; or a string goes and its entry stays, so the list stops falling.
func TestNoCreateStatementIsWrittenOutsideTheContractContext(t *testing.T) {
	t.Parallel()
	got := createCounts(t, "..")
	stillStanding := createStillStanding()
	for _, file := range slices.Sorted(maps.Keys(got)) {
		want, listed := stillStanding[file]
		switch {
		case !listed:
			t.Errorf("%s holds %d CREATE statements and is not on the list: declare the table in internal/core/contract (go-sql's ddl.Table)", file, got[file])
		case got[file] > want:
			t.Errorf("%s holds %d statements, the list %d: the list only falls", file, got[file], want)
		}
	}
	for _, file := range slices.Sorted(maps.Keys(stillStanding)) {
		if got[file] < stillStanding[file] {
			t.Errorf("%s holds %d statements and the list %d: lower the list", file, got[file], stillStanding[file])
		}
	}
}

// TestTheCreateCountSeesATableAndAViewWhenOneIsPlanted: a CREATE TABLE and a
// CREATE OR REPLACE VIEW in a string literal are found, a mention in a comment
// is not, and a file with none counts none.
// Risk: the reading goes blind to a form of the statement, and the test above
// holds nothing.
func TestTheCreateCountSeesATableAndAViewWhenOneIsPlanted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, src string
		want      int
	}{
		{"table", "package p\n\nconst a = `create table x (id INTEGER)`\n", 1},
		{"view", "package p\n\nconst a = \"CREATE OR REPLACE VIEW v AS SELECT 1\"\n", 1},
		{"temp", "package p\n\nconst a = \"CREATE TEMP TABLE t (i INT)\"\n", 1},
		{"two in one", "package p\n\nconst a = `CREATE TABLE a (i INT);\nCREATE VIEW b AS SELECT 1;`\n", 2},
		{"comment", "package p\n\n// CREATE TABLE x is not written here.\nconst a = \"none\"\n", 0},
		{"another statement", "package p\n\nconst a = \"CREATE INDEX i ON t (c)\"\n", 0},
	} {
		tables, views := createInSource(t, c.name, c.src)
		if got := tables + views; got != c.want {
			t.Errorf("%s: found %d statements, want %d", c.name, got, c.want)
		}
	}
}
