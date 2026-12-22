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
// gate/baselines.yaml holds how many they are, so a type added to the
// operations surface moves the list and the count where a reviewer reads
// them. The count falls as types are deleted, and rises only by a ruling that
// names each new type with its reason. Review holds the ruling and the reason:
// no test reads the merge base or asks for one.
// Risk: a type added to the api with the list and the count left behind, or a
// line written twice raising the count with no new type named.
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
	if !isTheList(listed, have) {
		t.Errorf("gate/api-types.txt is not the declared types, each once and sorted: it has %d lines for %d types", len(listed), len(have))
	}
	data, err := os.ReadFile(filepath.Join(root, "gate", "baselines.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want := "\napi_types: " + strconv.Itoa(len(listed)) + "\n"
	if !strings.Contains("\n"+string(data), want) {
		t.Errorf("gate/baselines.yaml holds no line %q: gate/api-types.txt lists %d types", strings.TrimSpace(want), len(listed))
	}
}

// isTheList is whether listed is have as it stands: order and repeats too.
func isTheList(listed, have []string) bool { return slices.Equal(listed, have) }

// TestALineWrittenTwiceIsNotTheApiList: the plant for the comparison above. A
// repeated line passes the two membership loops and, with the count raised to
// match, the count.
func TestALineWrittenTwiceIsNotTheApiList(t *testing.T) {
	t.Parallel()
	have := []string{"A", "B"}
	if !isTheList([]string{"A", "B"}, have) {
		t.Error("the list as declared is refused")
	}
	for name, listed := range map[string][]string{"a line twice": {"A", "B", "B"}, "out of order": {"B", "A"}} {
		if isTheList(listed, have) {
			t.Errorf("%s passes", name)
		}
	}
}
