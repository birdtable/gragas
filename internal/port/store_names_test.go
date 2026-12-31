package port_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// theTables are the published tables, spelled out here because the port must
// not import the contract context to learn them.
func theTables() []string {
	return []string{
		"dimensions", "tags", "tag_relations", "tag_terms", "tag_matchers", "scopes", "scope_tags",
		"rules", "rule_reasoning", "rulebook", "rule_tags", "rule_scopes", "exemptions",
		"exemption_sources", "rule_sources", "rule_relations", "rule_aliases",
	}
}

// named lists the string literals and the identifiers of src that are a table
// or a view of the product, or an identifier that says "view".
func named(t *testing.T, name string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	tables := map[string]bool{}
	for _, n := range theTables() {
		tables[n] = true
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return true
			}
			s, _ := strconv.Unquote(x.Value)
			for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r != '_' && (r < 'a' || r > 'z') }) {
				if tables[w] {
					found = append(found, name+": the string names the table "+w)
				}
			}
		case *ast.Ident:
			if tables[x.Name] || strings.Contains(strings.ToLower(x.Name), "view") {
				found = append(found, name+": the identifier "+x.Name+" names a table or a view")
			}
		}
		return true
	})
	return found
}

func TestNoTableOrViewNameAppearsInThePort(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("the port's files: %v, %v", files, err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range named(t, name, src) {
			t.Error(f)
		}
	}
}

func TestTheNamesTestSeesATableAndAViewWhenOneIsPlanted(t *testing.T) {
	t.Parallel()
	got := named(t, "plant.go", "package port\nconst q = \"SELECT rule_id FROM rule_sources\"\nfunc (r R) View() {}\n")
	if len(got) != 2 {
		t.Errorf("the plant of a table in a string and a View method was seen as %v, want 2 finds", got)
	}
}
