package coreapi_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"
)

// hints reads what the text of a hint begins with out of the package's source.
type hints struct {
	funcs map[string]*ast.FuncDecl
}

// begins is each text e may begin with, where in is the function it stands in
// and args what in's parameters were given, nil for not known. ok is false for
// one that the source does not say.
func (h hints) begins(e ast.Expr, in *ast.FuncDecl, args map[string][]string) (out []string, ok bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		s, err := strconv.Unquote(x.Value)
		return []string{s}, err == nil
	case *ast.BinaryExpr:
		return h.begins(x.X, in, args)
	case *ast.ParenExpr:
		return h.begins(x.X, in, args)
	case *ast.Ident:
		if given, is := args[x.Name]; is {
			return given, given != nil
		}
		return h.set(x.Name, in, args)
	case *ast.CallExpr:
		return h.called(x, in, args)
	}
	return nil, false
}

// set is begins of the variable name of in, over every := and = that sets it.
func (h hints) set(name string, in *ast.FuncDecl, args map[string][]string) (out []string, ok bool) {
	ok = true
	ast.Inspect(in.Body, func(n ast.Node) bool {
		as, is := n.(*ast.AssignStmt)
		if !is || as.Tok == token.ADD_ASSIGN || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, l := range as.Lhs {
			if id, is := l.(*ast.Ident); is && id.Name == name {
				got, known := h.begins(as.Rhs[i], in, args)
				out, ok = append(out, got...), ok && known
			}
		}
		return true
	})
	return out, ok && len(out) > 0
}

// called is begins of a call of one of the package's functions, over each of
// its returns, or of fmt.Sprintf, by its format.
func (h hints) called(call *ast.CallExpr, in *ast.FuncDecl, args map[string][]string) (out []string, ok bool) {
	name := ""
	switch f := call.Fun.(type) {
	case *ast.Ident:
		name = f.Name
	case *ast.SelectorExpr:
		name = f.Sel.Name
	}
	if name == "Sprintf" {
		return h.begins(call.Args[0], in, args)
	}
	fn := h.funcs[name]
	if fn == nil {
		return nil, false
	}
	given, at := map[string][]string{}, 0
	for _, p := range fn.Type.Params.List {
		for _, n := range p.Names {
			got, known := h.begins(call.Args[at], in, args)
			if !known {
				got = nil
			}
			given[n.Name], at = got, at+1
		}
	}
	ok = true
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if r, is := n.(*ast.ReturnStmt); is {
			got, known := h.begins(r.Results[0], fn, given)
			out, ok = append(out, got...), ok && known
		}
		return true
	})
	return out, ok && len(out) > 0
}

// TestNoAdviceIsALineToType: a refusal of this package that says its hint is
// advice gives one that begins with no command, and gives one.
//
// Risk: a line to type said to be advice is shown with <name> in it, which no
// shell runs as meant.
func TestNoAdviceIsALineToType(t *testing.T) {
	t.Parallel()
	files, err := fs.Glob(os.DirFS("."), "*.go")
	if err != nil {
		t.Fatal(err)
	}
	h, set := hints{map[string]*ast.FuncDecl{}}, token.NewFileSet()
	var decls []*ast.FuncDecl
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(set, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, is := d.(*ast.FuncDecl)
			if !is || fn.Body == nil {
				continue
			}
			decls = append(decls, fn)
			name := fn.Name.Name
			if _, twice := h.funcs[name]; twice {
				fn = nil // a name of two types: a call does not say which
			}
			h.funcs[name] = fn
		}
	}
	advised := 0
	for _, fn := range decls {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			lit, is := n.(*ast.CompositeLit)
			if !is {
				return true
			}
			hint, advice := adviceOf(lit)
			if !advice {
				return true
			}
			advised++
			at := set.Position(lit.Pos())
			if hint == nil {
				t.Errorf("%s: advice with no hint", at)
				return true
			}
			texts, known := h.begins(hint, fn, map[string][]string{})
			if !known {
				t.Errorf("%s: what the advice begins with is not in the source: say it there", at)
			}
			for _, s := range texts {
				if s == "" || strings.HasPrefix(s, "gragas ") {
					t.Errorf("%s: the advice begins with %q, a line to type", at, s)
				}
			}
			return true
		})
	}
	if advised < 10 {
		t.Errorf("control: %d refusals say their hint is advice", advised)
	}
}

// adviceOf is the hint of a refusal made as lit, and whether lit says in so
// many words that it is advice. One that hands on another's says nothing here.
func adviceOf(lit *ast.CompositeLit) (hint ast.Expr, advice bool) {
	for _, e := range lit.Elts {
		kv, is := e.(*ast.KeyValueExpr)
		if !is {
			continue
		}
		switch key, _ := kv.Key.(*ast.Ident); {
		case key == nil:
		case key.Name == "Hint", key.Name == "Next":
			hint = kv.Value
		case key.Name == "Advice":
			v, is := kv.Value.(*ast.Ident)
			advice = is && v.Name == "true"
		}
	}
	return hint, advice
}
