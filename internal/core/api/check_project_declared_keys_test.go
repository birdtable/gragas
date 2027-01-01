package coreapi_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// funcsOf are the functions of the sources in dir, tests left out, by name,
// and the text of each string constant that starts with Key, by its name.
func funcsOf(t *testing.T, dir string) (map[string][]*ast.FuncDecl, map[string]string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatal("no source in "+dir, err)
	}
	funcs, keys := map[string][]*ast.FuncDecl{}, map[string]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range parsed.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				funcs[d.Name.Name] = append(funcs[d.Name.Name], d)
			case *ast.GenDecl:
				keyConsts(d, keys)
			}
		}
	}
	return funcs, keys
}

// keyConsts puts into keys each constant of d named Key… that is a string.
func keyConsts(d *ast.GenDecl, keys map[string]string) {
	for _, spec := range d.Specs {
		v, ok := spec.(*ast.ValueSpec)
		if !ok || len(v.Values) != len(v.Names) {
			continue
		}
		for i, name := range v.Names {
			if lit, ok := v.Values[i].(*ast.BasicLit); ok && strings.HasPrefix(name.Name, "Key") {
				if text, err := strconv.Unquote(lit.Value); err == nil {
					keys[name.Name] = text
				}
			}
		}
	}
}

// namesIn are the names the body of f says.
func namesIn(f *ast.FuncDecl) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			out = append(out, id.Name)
		}
		return true
	})
	return out
}

// TestEveryDeclaredKeyIsGivenByACheck: each key check computes is named by a
// function of a check: one of this package, or one of the audit that a function
// of this package reaches. The lists of keys are no check. replace is the one
// exception: its check is written and nothing calls it; take it out of the
// list here when something does.
// Risk: a check is taken out, its key stays declared, and a rule that binds it
// is held by nothing without a word.
func TestEveryDeclaredKeyIsGivenByACheck(t *testing.T) {
	t.Parallel()
	here, _ := funcsOf(t, ".")
	audits, keys := funcsOf(t, filepath.Join("..", "audit"))
	lists := []string{"repoKeys", "unjudgedKeys", "ComputedKeys"}
	said := map[string]bool{}
	var next []string
	for name, decls := range here {
		if !slices.Contains(lists, name) {
			for _, f := range decls {
				next = append(next, namesIn(f)...)
			}
		}
	}
	for len(next) > 0 {
		name := next[len(next)-1]
		next = next[:len(next)-1]
		if said[name] || slices.Contains(lists, name) {
			continue
		}
		said[name] = true
		for _, f := range audits[name] {
			next = append(next, namesIn(f)...)
		}
	}
	var none []string
	for name, key := range keys {
		if audit.Computed(key) && !said[name] {
			none = append(none, key)
		}
	}
	slices.Sort(none)
	if want := []string{audit.KeyReplace}; !slices.Equal(none, want) {
		t.Errorf("the keys no check gives are %q, want %q", none, want)
	}
	for _, key := range audit.ComputedKeys() {
		if !slices.Contains(slices.Collect(maps.Values(keys)), key) {
			t.Errorf("the key %q has no constant named Key… for this test to follow", key)
		}
	}
}
