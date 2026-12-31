package coreapi_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// hints reads what the text of a hint begins with out of a package's source.
type hints struct {
	set   *token.FileSet
	decls []*ast.FuncDecl
	// funcs is each function by its name, nil for a name of two types: a call
	// does not say which.
	funcs map[string]*ast.FuncDecl
	// says is the text of each constant that is one literal.
	says map[string]string
	// asked is each variable being read, so one set from itself ends.
	asked map[string]bool
}

// sourceIn is the hints of the package in the folder dir, its tests left out.
func sourceIn(t *testing.T, dir string) hints {
	t.Helper()
	files, err := fs.Glob(os.DirFS(dir), "*.go")
	if err != nil {
		t.Fatal(err)
	}
	h := hints{set: token.NewFileSet(), funcs: map[string]*ast.FuncDecl{}, says: map[string]string{}, asked: map[string]bool{}}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(h.set, filepath.Join(dir, file), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if g, is := d.(*ast.GenDecl); is && g.Tok == token.CONST {
				h.constants(g)
			}
			fn, is := d.(*ast.FuncDecl)
			if !is || fn.Body == nil {
				continue
			}
			h.decls = append(h.decls, fn)
			name := fn.Name.Name
			if _, twice := h.funcs[name]; twice {
				fn = nil
			}
			h.funcs[name] = fn
		}
	}
	return h
}

// constants keeps what each constant of g begins with, where that is a literal.
func (h hints) constants(g *ast.GenDecl) {
	for _, spec := range g.Specs {
		v, is := spec.(*ast.ValueSpec)
		if !is || len(v.Names) != len(v.Values) {
			continue
		}
		for i, n := range v.Names {
			first := v.Values[i]
			for sum, is := first.(*ast.BinaryExpr); is; sum, is = first.(*ast.BinaryExpr) {
				first = sum.X
			}
			if lit, is := first.(*ast.BasicLit); is && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					h.says[n.Name] = s
				}
			}
		}
	}
}

// parameter is which parameter of in has the name name, -1 for none.
func parameter(name string, in *ast.FuncDecl) int {
	at := 0
	for _, p := range in.Type.Params.List {
		for _, n := range p.Names {
			if n.Name == name {
				return at
			}
			at++
		}
	}
	return -1
}

// handed is begins of the parameter at of in, over each call of in the package
// makes.
func (h hints) handed(at int, in *ast.FuncDecl) (out []string, ok bool) {
	if h.funcs[in.Name.Name] != in {
		return nil, false
	}
	ok = true
	for _, from := range h.decls {
		ast.Inspect(from.Body, func(n ast.Node) bool {
			call, is := n.(*ast.CallExpr)
			if !is || calledName(call) != in.Name.Name || at >= len(call.Args) {
				return true
			}
			got, known := h.begins(call.Args[at], from, map[string][]string{})
			out, ok = append(out, got...), ok && known
			return true
		})
	}
	return out, ok
}

// calledName is the name of the function call calls, "" for one with none.
func calledName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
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
		if s, is := h.says[x.Name]; is {
			return []string{s}, true
		}
		at := in.Name.Name + " " + x.Name
		if h.asked[at] {
			return nil, true // a variable set from itself says nothing new
		}
		h.asked[at] = true
		defer delete(h.asked, at)
		out, ok := h.assigned(x.Name, in, args)
		if i := parameter(x.Name, in); i >= 0 {
			from, known := h.handed(i, in)
			out, ok = append(out, from...), ok && known
		}
		return out, ok && len(out) > 0
	case *ast.CallExpr:
		return h.called(x, in, args)
	}
	return nil, false
}

// assigned is begins of the variable name of in, over every := and = that sets
// it.
func (h hints) assigned(name string, in *ast.FuncDecl, args map[string][]string) (out []string, ok bool) {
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
	return out, ok
}

// called is begins of a call of one of the package's functions, over each of
// its returns, of a function made in in, by its one return, of fmt.Sprintf, by
// its format, or of what joins texts or hides the names in one, by the text.
func (h hints) called(call *ast.CallExpr, in *ast.FuncDecl, args map[string][]string) (out []string, ok bool) {
	name := calledName(call)
	if name == "Sprintf" || name == "Mask" || name == "saidSentence" {
		return h.begins(call.Args[0], in, args)
	}
	if name == "Join" {
		return h.joined(call.Args[0], in, args)
	}
	fn := h.funcs[name]
	if fn == nil {
		return h.closed(name, in)
	}
	given, at := map[string][]string{}, 0
	for _, p := range fn.Type.Params.List {
		for _, n := range p.Names {
			if at >= len(call.Args) {
				// another of that name, a method or a variable: not this function
				return h.closed(name, in)
			}
			got, known := h.begins(call.Args[at], in, args)
			if known && got == nil {
				got = []string{}
			}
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

// joined is begins of the texts of the list e, by what in appends to it.
func (h hints) joined(e ast.Expr, in *ast.FuncDecl, args map[string][]string) (out []string, ok bool) {
	list, is := e.(*ast.Ident)
	if !is {
		return nil, false
	}
	ok = true
	ast.Inspect(in.Body, func(n ast.Node) bool {
		call, is := n.(*ast.CallExpr)
		if !is || calledName(call) != "append" {
			return true
		}
		if to, is := call.Args[0].(*ast.Ident); is && to.Name == list.Name {
			for _, a := range call.Args[1:] {
				got, known := h.begins(a, in, args)
				out, ok = append(out, got...), ok && known
			}
		}
		return true
	})
	return out, ok && len(out) > 0
}

// closed is begins of a call of name, a function in makes and calls, over its
// returns.
func (h hints) closed(name string, in *ast.FuncDecl) (out []string, ok bool) {
	ok = true
	ast.Inspect(in.Body, func(n ast.Node) bool {
		as, is := n.(*ast.AssignStmt)
		if !is || len(as.Lhs) != 1 {
			return true
		}
		to, named := as.Lhs[0].(*ast.Ident)
		made, is := as.Rhs[0].(*ast.FuncLit)
		if !named || !is || to.Name != name {
			return true
		}
		ast.Inspect(made.Body, func(n ast.Node) bool {
			if r, is := n.(*ast.ReturnStmt); is && len(r.Results) == 1 {
				got, known := h.begins(r.Results[0], in, map[string][]string{})
				out, ok = append(out, got...), ok && known
			}
			return true
		})
		return false
	})
	return out, ok && len(out) > 0
}

// notInSource is whether the hint of the function name has first words that the
// source does not say; beside each is why it is words to act on.
func notInSource(name string) bool {
	_, is := map[string]string{
		"unlisted":    "an adapter's own mend, a sentence of what to do at the host, or this package's where it has none",
		"MaskRefusal": "a rule's refusal again, its names hidden",
		"ruleStore":   "a rule's refusal, held to this where it is made",
	}[name]
	return is
}

// lineLike is whether text is one of the sentences that begin as a command does.
func lineLike(text string) bool {
	return slices.Contains([]string{
		"gragas release --apply writes a release folder; tag the folder it wrote",
		"git fetch --tags, or release the rulebook first",
	}, text)
}

// TestNoAdviceIsALineToType: what this package, the project's records and the
// commands say is advice begins with no command, and is there, and what the two
// packages with toType say is a line to type begins with one.
//
// Risk: a line to type said to be advice is shown with <name> in it, which no
// shell runs as meant.
func TestNoAdviceIsALineToType(t *testing.T) {
	t.Parallel()
	for _, pkg := range []struct {
		dir string
		// many and lines are the least times the source says advice and a line
		// to type. The project's records give lines alone.
		many, lines int
	}{{".", 90, 15}, {"../project", 0, 2}, {"../../cli/root", 4, 0}} {
		h, advised, typed := sourceIn(t, pkg.dir), 0, 0
		for _, fn := range h.decls {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, is := n.(*ast.CallExpr); is && calledName(call) == "toType" {
					texts, _ := h.begins(call.Args[0], fn, map[string][]string{})
					if len(texts) > 0 {
						typed++
					}
					for _, s := range texts {
						if s != "" && !strings.HasPrefix(s, "gragas ") && !strings.HasPrefix(s, "git ") {
							t.Errorf("%s: the line to type begins with %q, no command", h.set.Position(n.Pos()), s)
						}
					}
				}
				hint, advice := advisedIn(n)
				if !advice || fn.Name.Name == "advise" {
					return true
				}
				advised++
				at := h.set.Position(n.Pos())
				if hint == nil {
					t.Errorf("%s: advice with no hint", at)
					return true
				}
				texts, known := h.begins(hint, fn, map[string][]string{})
				elsewhere := notInSource(fn.Name.Name)
				if !known && !elsewhere {
					t.Errorf("%s: what the advice begins with is not in the source: say it there", at)
				}
				for _, s := range texts {
					command := strings.HasPrefix(s, "gragas ") || strings.HasPrefix(s, "git ")
					if s == "" && !elsewhere || command && !lineLike(s) {
						t.Errorf("%s: the advice begins with %q, a line to type", at, s)
					}
				}
				return true
			})
		}
		if advised < pkg.many || typed < pkg.lines {
			t.Errorf("control: %s says %d times that a hint is advice and %d times that it is a line to type, want %d and %d or more",
				pkg.dir, advised, typed, pkg.many, pkg.lines)
		}
	}
}

// advisedIn is the hint that n, a refusal or an ending made there or a call of
// advise, says is advice, and whether it says so in so many words. One that
// hands on another's says nothing here. A rule's refusal has only advice.
func advisedIn(n ast.Node) (hint ast.Expr, advice bool) {
	if call, is := n.(*ast.CallExpr); is && calledName(call) == "advise" {
		return call.Args[0], true
	}
	lit, is := n.(*ast.CompositeLit)
	if !is {
		return nil, false
	}
	if of, is := lit.Type.(*ast.SelectorExpr); is && of.Sel.Name == "RuleRefused" {
		advice = true
	}
	for _, e := range lit.Elts {
		kv, is := e.(*ast.KeyValueExpr)
		if !is {
			continue
		}
		switch key, _ := kv.Key.(*ast.Ident); {
		case key == nil:
		case slices.Contains([]string{"Hint", "Next", "next"}, key.Name):
			hint = kv.Value
		case key.Name == "Advice", key.Name == "prose":
			v, is := kv.Value.(*ast.Ident)
			advice = is && v.Name == "true"
		}
	}
	return hint, advice
}

// TestAnEndingTakesARefusalsAdviceWithItsSteps: a command's ending made of a
// refusal's steps says too, by the same refusal, whether they are advice.
//
// Risk: advice given up for the command's help where one word of it is hidden,
// or a line given with <name> in it.
func TestAnEndingTakesARefusalsAdviceWithItsSteps(t *testing.T) {
	t.Parallel()
	h, made := sourceIn(t, "../../cli/root"), 0
	of := func(e ast.Expr, method string) string {
		call, is := e.(*ast.CallExpr)
		if !is {
			return ""
		}
		sel, is := call.Fun.(*ast.SelectorExpr)
		if !is || sel.Sel.Name != method || len(call.Args) > 0 {
			return ""
		}
		return types.ExprString(sel.X)
	}
	for _, fn := range h.decls {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			lit, is := n.(*ast.CompositeLit)
			if !is {
				return true
			}
			steps, advice := "", ""
			for _, e := range lit.Elts {
				kv, is := e.(*ast.KeyValueExpr)
				if !is {
					continue
				}
				switch key, _ := kv.Key.(*ast.Ident); {
				case key == nil:
				case key.Name == "steps":
					steps = of(kv.Value, "Steps")
				case key.Name == "prose":
					advice = of(kv.Value, "Advice")
				}
			}
			if steps == "" {
				return true
			}
			if made++; advice != steps {
				t.Errorf("%s: the ending takes the steps of %s and not whether they are advice", h.set.Position(n.Pos()), steps)
			}
			return true
		})
	}
	if made < 4 {
		t.Errorf("control: %d endings are made of a refusal's steps, want 4 or more", made)
	}
}
