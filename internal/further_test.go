package internal

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// furtherPlaces is each function of coreapi that may name what looks past the
// fetched copy of a release, by the name. explain and query alone set further,
// since they show what a release says and judge nothing, run nothing and change no
// project by it. check judges by a release, so it never sets further: it looks
// on through checkReaders alone, which first asks who vouches for the release,
// and foundThrough and copyOf name the project's release for those readers.
// checkerSiteOf takes from it the package the lock names, and opens nothing.
func furtherPlaces() map[string][]string {
	return map[string][]string{
		"further":        {"ExplainProject", "QueryProject", "readers", "releaseOfOne"},
		"furtherReaders": {"checkReaders", "readers", "releaseOfOne"},
		"ownRelease":     {"checkerSiteOf", "copyOf", "foundThrough", "packageChecks"},
	}
}

// furtherUses is the functions of files that name each of furtherPlaces, sorted.
func furtherUses(files []*ast.File) map[string][]string {
	out := map[string][]string{}
	for _, f := range files {
		for _, d := range f.Decls {
			in := "a declaration"
			var body ast.Node = d
			if fn, ok := d.(*ast.FuncDecl); ok {
				in = fn.Name.Name
				if fn.Body == nil {
					continue
				}
				body = fn.Body
			} else if g, ok := d.(*ast.GenDecl); !ok || g.Tok == token.TYPE {
				continue // the field's own declaration
			}
			ast.Inspect(body, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				if _, held := furtherPlaces()[id.Name]; held && !slices.Contains(out[id.Name], in) {
					out[id.Name] = append(out[id.Name], in)
				}
				return true
			})
		}
	}
	for _, in := range out {
		slices.Sort(in)
	}
	return out
}

// TestOnlyExplainAndQueryLookPastTheFetchedCopy: no other command of coreapi
// opens the reading of a project's installed package, but for check, through
// checkReaders and once the release is vouched for, and each of the places
// named is still there.
//
// Risk: a command that judges, runs or writes reads a package that no source
// was asked for.
func TestOnlyExplainAndQueryLookPastTheFetchedCopy(t *testing.T) {
	t.Parallel()
	names, err := filepath.Glob(filepath.Join(root, pinnedPkg, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if got := furtherUses(files); !maps.EqualFunc(got, furtherPlaces(), slices.Equal[[]string]) {
		t.Errorf("the installed package is opened in %v, want %v", got, furtherPlaces())
	}
	planted, err := parser.ParseFile(fset, "planted.go", "package coreapi\n\nfunc StatusAt(ask ProjectAsk) { ask.further = true }\n\nvar open = ProjectAsk{further: true}\n", parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got := furtherUses([]*ast.File{planted})["further"]; !slices.Equal(got, []string{"StatusAt", "a declaration"}) {
		t.Errorf("a planted command that looks further is found in %v", got)
	}
}
