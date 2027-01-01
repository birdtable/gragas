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
func namesIn(f ast.Node) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			out = append(out, id.Name)
		}
		return true
	})
	return out
}

// reachedFrom are the names the functions of from reach among those of in:
// it starts at what they call as audit.X, so a name the two packages share
// reaches nothing, and the lists of keys are left out.
func reachedFrom(from, in map[string][]*ast.FuncDecl) map[string]bool {
	lists := []string{"repoKeys", "unjudgedKeys", "ComputedKeys"}
	said := map[string]bool{}
	var next []string
	for name, decls := range from {
		if !slices.Contains(lists, name) {
			for _, f := range decls {
				next = append(next, takenFrom(f, "audit")...)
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
		for _, f := range in[name] {
			next = append(next, namesIn(f)...)
		}
	}
	return said
}

// takenFrom are the names f takes from the package it knows as pkg.
func takenFrom(f ast.Node, pkg string) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
				out = append(out, sel.Sel.Name)
			}
		}
		return true
	})
	return out
}

// keyOfFinding is the expression f gives a finding's key by: the key handed to
// found, or the Key of a finding that is written out.
func keyOfFinding(n ast.Node) ast.Expr {
	switch n := n.(type) {
	case *ast.CallExpr:
		if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "found" && len(n.Args) > 1 {
			return n.Args[1]
		}
	case *ast.CompositeLit:
		if id, ok := n.Type.(*ast.Ident); !ok || id.Name != "Finding" {
			return nil
		}
		for _, e := range n.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Key" {
					return kv.Value
				}
			}
		}
	}
	return nil
}

// givenIn puts into given the key names f puts on a finding. A key held in a
// variable is any that the function it is set from names.
func givenIn(f *ast.FuncDecl, in map[string][]*ast.FuncDecl, given map[string]bool) {
	from := map[string]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		if set, ok := n.(*ast.AssignStmt); ok && len(set.Lhs) == 1 && len(set.Rhs) == 1 {
			name, named := set.Lhs[0].(*ast.Ident)
			call, called := set.Rhs[0].(*ast.CallExpr)
			if named && called {
				if fn, ok := call.Fun.(*ast.Ident); ok {
					from[name.Name] = fn.Name
				}
			}
		}
		key := keyOfFinding(n)
		if key == nil {
			return true
		}
		for _, name := range namesIn(key) {
			given[name] = true
			for _, maker := range in[from[name]] {
				for _, of := range namesIn(maker) {
					given[of] = true
				}
			}
		}
		return true
	})
}

// calleeOf is the name of the function or method n calls, "" for any other
// node.
func calleeOf(n ast.Node) string {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return ""
	}
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

// givesBound says whether f hands the rule bound to the record's key to
// ruleFinding, as in ruleFinding(c.counts.rule, f).
func givesBound(f *ast.FuncDecl) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if calleeOf(n) == "ruleFinding" {
			found = found || slices.Contains(namesIn(n.(*ast.CallExpr).Args[0]), "counts")
		}
		return true
	})
	return found
}

// ruled are the key names whose rule this package puts on a finding made
// elsewhere: by digest in ruleByDigest, and for the record of old findings in
// the function that hands the bound rule to ruleFinding. Each counts only while
// some function calls that one.
func ruled(here map[string][]*ast.FuncDecl) map[string]bool {
	called := map[string]bool{}
	for _, decls := range here {
		for _, f := range decls {
			ast.Inspect(f, func(n ast.Node) bool {
				called[calleeOf(n)] = true
				return true
			})
		}
	}
	out := map[string]bool{}
	for name, decls := range here {
		for _, f := range decls {
			if called[name] && name == "ruleByDigest" {
				for _, n := range namesIn(f) {
					out[n] = true
				}
			}
			if called[name] && givesBound(f) {
				out["KeyBaselines"] = true
			}
		}
	}
	return out
}

// TestEveryDeclaredKeyIsGivenByACheck: each key check computes is put on a
// finding: by a function of the audit that a function of this package reaches,
// or by this package where it puts the rule on. A list that names a key, as the
// one of the keys a check judges under, gives none.
// Risk: a check is taken out, its key stays declared, and a rule that binds it
// is held by nothing without a word.
func TestEveryDeclaredKeyIsGivenByACheck(t *testing.T) {
	t.Parallel()
	here, _ := funcsOf(t, ".")
	audits, keys := funcsOf(t, filepath.Join("..", "audit"))
	given := ruled(here)
	for name := range reachedFrom(here, audits) {
		for _, f := range audits[name] {
			givenIn(f, audits, given)
		}
	}
	var none []string
	for name, key := range keys {
		if audit.Computed(key) && !given[name] {
			none = append(none, key)
		}
	}
	slices.Sort(none)
	if len(none) != 0 {
		t.Errorf("no check gives the keys %q", none)
	}
	for _, key := range audit.ComputedKeys() {
		if !slices.Contains(slices.Collect(maps.Values(keys)), key) {
			t.Errorf("the key %q has no constant named Key… for this test to follow", key)
		}
	}
}
