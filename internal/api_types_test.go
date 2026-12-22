package internal

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// apiTypes is every exported type the package internal/core/api declares in a
// file that is not a test, sorted.
func apiTypes(t *testing.T) []string {
	t.Helper()
	dir := filepath.Join(root, "internal", "core", "api")
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, s := range g.Specs {
				if ts := s.(*ast.TypeSpec); ts.Name.IsExported() {
					out = append(out, ts.Name.Name)
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

// TestTheApiTypesAreTheListAndTheListIsCountedInTheBaselines: the exported
// types of internal/core/api are the lines of gate/api-types.txt, and
// gate/baselines.json holds how many they are, so a type added to the
// operations surface moves the list and the count where a reviewer reads
// them, and the count only falls as types are deleted. Risk: a type added to
// the api with the list and the count left behind.
func TestTheApiTypesAreTheListAndTheListIsCountedInTheBaselines(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(root, "gate", "api-types.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for line := range strings.SplitSeq(string(b), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			listed = append(listed, line)
		}
	}
	have := apiTypes(t)
	for _, n := range have {
		if !slices.Contains(listed, n) {
			t.Errorf("internal/core/api declares the type %s, which gate/api-types.txt does not list", n)
		}
	}
	for _, n := range listed {
		if !slices.Contains(have, n) {
			t.Errorf("gate/api-types.txt lists %s, which internal/core/api no longer declares", n)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "gate", "baselines.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := "\napi_types: " + strconv.Itoa(len(listed)) + "\n"
	if !strings.Contains("\n"+string(data), want) {
		t.Errorf("gate/baselines.json holds no line %q: gate/api-types.txt lists %d types", strings.TrimSpace(want), len(listed))
	}
}
