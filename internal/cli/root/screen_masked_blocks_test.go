package root

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestEveryBlockOfAScreenHasItsCaseInTheMask: each kind of block the model
// declares is masked in every word, or is one the ending makes after the mask.
// Planted failure: a new block with no case, which maskedBlock gives back bare.
//
// Risk: a listed name is shown.
func TestEveryBlockOfAScreenHasItsCaseInTheMask(t *testing.T) {
	t.Parallel()
	const name = "zorb"
	samples := map[string]model.Block{
		"Heading": model.Heading{Text: name},
		"Reads":   model.Reads{What: name},
		"Table":   model.Table{Columns: []model.Column{{Title: name}}, Rows: [][]string{{name}}},
		"List":    model.List{Items: []string{name}},
		"Copied":  model.Copied{Lines: []string{name}},
		"Note":    model.Note{Text: name},
	}
	// made in end, from words masked there
	after := []string{"Closing", "DryRunFooter"}
	file, err := parser.ParseFile(token.NewFileSet(), "../../model/screen.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var declared []string
	for _, d := range file.Decls {
		if f, ok := d.(*ast.FuncDecl); ok && f.Recv != nil && f.Name.Name == "block" {
			if id, ok := f.Recv.List[0].Type.(*ast.Ident); ok {
				declared = append(declared, id.Name)
			}
		}
	}
	slices.Sort(declared)
	if want := slices.Sorted(slices.Values(append(slices.Collect(maps.Keys(samples)), after...))); !slices.Equal(declared, want) {
		t.Fatalf("the model declares %v, and this test covers %v", declared, want)
	}
	for kind, b := range samples {
		got := fmt.Sprintf("%+v", maskedBlock(func(s string) string { return strings.ReplaceAll(s, name, "<name>") }, b))
		if strings.Contains(got, name) || !strings.Contains(got, "<name>") {
			t.Errorf("%s is not masked: %s", kind, got)
		}
	}
}
