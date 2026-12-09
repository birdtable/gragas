package internal

// The trust line for the Go types themselves (S14, arch.ports.19): a field
// of a hand-written type whose doc says "Display only" is prose or a place
// to show, and the project check decides nothing on one. The walk is the
// contract test's (trust), read against those fields instead of the
// contract's: each condition, switch, case, range, comparison, logical
// operator and map key of the packages that check a project is held to read
// none of them.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// markedTypes are the packages whose hand-written fields the project check
// reads, each read for its "Display only" marks.
func markedTypes() []string {
	return []string{"internal/model", "internal/core/release"}
}

// projectCheckers are the packages that check a project, each with whether
// a file of it is walked: the whole of the project package, and coreapi's
// files of the project check, which are named check_project. coreapi's other
// files are other commands', and are not held here.
func projectCheckers() map[string]func(file string) bool {
	return map[string]func(string) bool{
		"internal/core/project": func(string) bool { return true },
		"internal/core/api":     func(f string) bool { return strings.HasPrefix(f, "check_project") },
	}
}

// checkFuncs are the functions of the project check in coreapi, each of
// which must be in a walked file: a file renamed out of the walk, or a step
// of the check moved to another file, is red, never walked past unseen.
func checkFuncs() []string {
	return []string{"CheckProjectAt", "checkProject", "releaseChecks", "engineReady", "stateChecks", "withdrawnChecks", "readWithdrawn"}
}

// displayMarked is whether doc marks a field display only: a sentence that
// begins "Display only", wrapped across lines or not, and no "Decides:"
// beside it.
func displayMarked(doc string) bool {
	doc = " " + strings.Join(strings.Fields(doc), " ")
	if strings.Contains(doc, "Decides:") {
		return false
	}
	for _, s := range []string{" Display only.", " Display only:", " Display only,"} {
		if strings.Contains(doc, s) {
			return true
		}
	}
	return false
}

// displayFields are the fields of pkg's struct types that files mark
// display only, each named "pkg.Type.Field".
func displayFields(pkg *types.Package, files []*ast.File) map[*types.Var]string {
	marked := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range g.Specs {
				ts, ok := s.(*ast.TypeSpec)
				if !ok {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, fl := range st.Fields.List {
					if displayMarked(fl.Doc.Text() + fl.Comment.Text()) {
						for _, id := range fl.Names {
							marked[ts.Name.Name+"."+id.Name] = true
						}
					}
				}
			}
		}
	}
	out := map[*types.Var]string{}
	for v, name := range fieldsOf(pkg) {
		if marked[name] {
			out[v] = pkg.Name() + "." + name
		}
	}
	return out
}

// fieldWalk is the export data of the walked and marked packages, one
// importer over it, and the display-only fields of the marked ones.
type fieldWalk struct {
	module string
	fset   *token.FileSet
	pkgs   map[string]exportedPkg
	imp    types.Importer
	fields map[*types.Var]string
	names  map[*ast.File]string // each parsed file's base name
}

func newFieldWalk(t *testing.T) *fieldWalk {
	t.Helper()
	tb := table(t)
	pkgs, err := exported(tb.Module, append(slices.Sorted(maps.Keys(projectCheckers())), markedTypes()...))
	if err != nil {
		t.Fatal(err)
	}
	w := &fieldWalk{module: tb.Module, fset: token.NewFileSet(), pkgs: pkgs, fields: map[*types.Var]string{}, names: map[*ast.File]string{}}
	w.imp = fromExports(w.fset, pkgs)
	for _, p := range markedTypes() {
		files := w.parse(t, p)
		pkg, err := w.imp.Import(w.module + "/" + p)
		if err != nil {
			t.Fatal(err)
		}
		n := len(w.fields)
		for v, name := range displayFields(pkg, files) {
			w.fields[v] = name
		}
		if len(w.fields) == n {
			t.Fatalf("%s marks no field display only: the walk would hold nothing of it", p)
		}
	}
	return w
}

// parse is the non-test files of the package p, with their comments.
func (w *fieldWalk) parse(t *testing.T, p string) []*ast.File {
	t.Helper()
	l, ok := w.pkgs[w.module+"/"+p]
	if !ok || l.Error != nil || len(l.GoFiles) == 0 {
		t.Fatalf("go list did not read %s: %+v", p, l.Error)
	}
	var files []*ast.File
	for _, name := range l.GoFiles {
		f, err := parser.ParseFile(w.fset, filepath.Join(root, p, name), nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		w.names[f] = name
		files = append(files, f)
	}
	return files
}

// reads type-checks files as the package path and answers each condition of
// the files walk keeps that reads a display-only field, and the top-level
// functions those files declare. A package that does not type-check fails
// the test: what cannot be read cannot be said to hold.
func (w *fieldWalk) reads(t *testing.T, path string, files []*ast.File, walk func(string) bool) (reads, funcs []string) {
	t.Helper()
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	if _, err := (&types.Config{Importer: w.imp}).Check(path, w.fset, files, info); err != nil {
		t.Fatalf("%s does not type-check, so its reads are not known: %v", path, err)
	}
	var walked []*ast.File
	for _, f := range files {
		if walk(w.names[f]) {
			walked = append(walked, f)
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil {
					funcs = append(funcs, fd.Name.Name)
				}
			}
		}
	}
	tr := &trust{fset: w.fset, info: info, fields: w.fields, decides: map[string]bool{}, seen: map[token.Pos]bool{}}
	return tr.displayReads(walked), funcs
}

// TestTheProjectCheckDecidesOnNoDisplayOnlyField: S14. No condition of the
// project check reads a field of the model's or the release's types that its
// doc marks display only, and each step of the check is in a file the walk
// reads. Planted failure: a withdrawal's reason read in a comparison is
// found, and so is one in a file named as the check's; the clean controls, a
// read of the release withdrawn, and the reason read in a file of another
// command, are not.
func TestTheProjectCheckDecidesOnNoDisplayOnlyField(t *testing.T) {
	t.Parallel()
	w := newFieldWalk(t)
	plant := func(name, body string, walk func(string) bool) []string {
		src := "package planted\n\nimport \"" + w.module + "/internal/core/release\"\n\n" + body
		f, err := parser.ParseFile(w.fset, name, src, 0)
		if err != nil {
			t.Fatalf("the plant does not parse: %v", err)
		}
		w.names[f] = name
		reads, _ := w.reads(t, "planted", []*ast.File{f}, walk)
		return reads
	}
	reason := "func f(e release.Withdrawal) bool { return e.Reason != \"\" }\n"
	api := projectCheckers()["internal/core/api"]
	for name, c := range map[string]struct {
		file, body string
		walk       func(string) bool
		want       []string
	}{
		"a reason read":                           {"planted.go", reason, func(string) bool { return true }, []string{"planted.go:5: a comparison reads release.Withdrawal.Reason"}},
		"a reason read in a file of the check":    {"check_project_planted.go", reason, api, []string{"check_project_planted.go:5: a comparison reads release.Withdrawal.Reason"}},
		"the release withdrawn read (control)":    {"planted.go", "func f(e release.Withdrawal) bool { return e.Release != \"\" }\n", func(string) bool { return true }, nil},
		"a reason read in another command's file": {"explain_planted.go", reason, api, nil},
	} {
		if got := plant(c.file, c.body, c.walk); !slices.Equal(got, c.want) {
			t.Errorf("%s: found %q, want %q", name, got, c.want)
		}
	}
	var funcs []string
	for _, p := range slices.Sorted(maps.Keys(projectCheckers())) {
		reads, declared := w.reads(t, w.module+"/"+p, w.parse(t, p), projectCheckers()[p])
		funcs = append(funcs, declared...)
		for _, r := range reads {
			t.Error(r + ", which is display only: decide on a field that says what it decides, or mark this one with the decision it drives")
		}
	}
	for _, fn := range checkFuncs() {
		if !slices.Contains(funcs, fn) {
			t.Errorf("%s is a step of the project check in no file the walk reads: name its file check_project, or walk the file it is in", fn)
		}
	}
	t.Logf("walked %d functions of the project check against %d display-only fields of %v", len(funcs), len(w.fields), markedTypes())
}
