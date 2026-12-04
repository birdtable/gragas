package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

const affectedUsage = `usage: gragas-dev affected [-C dir] <base>
`

// affectedFields are the fields of go list's package that the selection reads.
const affectedFields = "ImportPath,Name,GoFiles,TestGoFiles,XTestGoFiles,Imports,Deps,TestImports,XTestImports,Error"

// testkitModule is the test kit whose Build, BuildAt and Install build a program for a test.
const testkitModule = "github.com/birdtable/go-testkit"

// goBuildText is a go command that makes a binary, written in a string that a test runs.
var goBuildText = regexp.MustCompile(`(^|[\s;(|&{])go\s+(build|install)\b`)

// runAffected is the affected command, which tells a check the packages to vet, lint and test for the change
// between <base> and HEAD, one line each: the package as a pattern from the root, a tab, and why it is chosen.
// It fails toward the whole module, printed as the one line ./...: a change to a file that is not Go (a test
// may read any file of the tree), to go.mod or go.sum, or to a Go file of no listed package selects it all. A
// change to a package's code selects the package, every package that depends on it, and every package whose
// tests import one of those; a change to a test file selects its own package. Whatever changed, it also
// selects every package whose tests reach the tree's root (a ".." path, a root helper of a test package, git's
// top level or go's GOMOD), and, when a program's import graph changed, every package whose tests build one
// (the test kit's Build, a go build or a go install). All of it is read from the source, never from a list.
func runAffected(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("affected", flag.ContinueOnError)
	fl.SetOutput(stderr)
	root := fl.String("C", ".", "the module's root")
	if err := fl.Parse(args); err != nil || fl.NArg() != 1 {
		talk.Text(affectedUsage)
		return exitUsage
	}
	lines, err := affectedIn(ctx, environ, *root, fl.Arg(0), affectedMarks)
	if err != nil {
		talk.Text("gragas-dev affected: " + err.Error() + "\n")
		return exitFailed
	}
	out := &say.Speaker{W: stdout}
	for _, l := range lines {
		out.Text(l.pattern + "\t" + l.why + "\n")
	}
	return exitDone
}

// marksReader reads the marks of the module's tests from the source read gives by its path from the root.
type marksReader func(byPath map[string]*affectedPackage, read func(string) ([]byte, error)) (map[string]testMarks, error)

// affectedIn is the selection for the module in dir and its change from base to HEAD, with the tests' marks
// read by marksOf.
func affectedIn(ctx context.Context, environ []string, dir, base string, marksOf marksReader) ([]affectedLine, error) {
	diff, err := output(ctx, environ, dir, nil, "git", "diff", "--name-only", "--no-renames", base+"...HEAD")
	if err != nil {
		return nil, err
	}
	modOut, err := goOver(ctx, environ, dir, "list", "-m")
	if err != nil {
		return nil, err
	}
	listed, err := goOver(ctx, environ, dir, "list", "-e", "-json="+affectedFields, "./...")
	if err != nil {
		return nil, err
	}
	pkgs, err := affectedPackages(listed)
	if err != nil {
		return nil, err
	}
	var changed []string
	for l := range strings.Lines(string(diff)) {
		if l = strings.TrimRight(l, "\r\n"); l != "" {
			changed = append(changed, l)
		}
	}
	tree := os.DirFS(dir)
	read := func(name string) ([]byte, error) { return fs.ReadFile(tree, name) }
	return affectedSelect(strings.TrimSpace(string(modOut)), pkgs, changed, read, marksOf), nil
}

// affectedPackage is what go list says of one package of the module.
type affectedPackage struct {
	ImportPath   string
	Name         string
	GoFiles      []string
	TestGoFiles  []string
	XTestGoFiles []string
	Imports      []string
	Deps         []string
	TestImports  []string
	XTestImports []string
	Error        *struct{ Err string }
	rel          string
}

// affectedLine is one package of the selection, as a go pattern from the root, and why it is chosen.
type affectedLine struct{ pattern, why string }

// affectedPackages reads the stream of JSON objects go list -json prints.
func affectedPackages(listed []byte) ([]affectedPackage, error) {
	dec := json.NewDecoder(strings.NewReader(string(listed)))
	var out []affectedPackage
	for {
		var p affectedPackage
		err := dec.Decode(&p)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, errors.New("could not read go list's packages: " + err.Error())
		}
		out = append(out, p)
	}
}

// affectedSelect is the selection for the changed files, by the module's packages and the marks marksOf reads
// from the source that read gives by its path from the root.
func affectedSelect(mod string, pkgs []affectedPackage, changed []string, read func(string) ([]byte, error), marksOf marksReader) []affectedLine {
	whole := func(why string) []affectedLine { return []affectedLine{{"./...", why}} }
	if len(changed) == 0 {
		return whole("no file changed against the base, so nothing narrows the test")
	}
	byPath, byRel := map[string]*affectedPackage{}, map[string]string{}
	for i := range pkgs {
		p := &pkgs[i]
		if p.Error != nil {
			first, _, _ := strings.Cut(p.Error.Err, "\n")
			return whole("go list could not read " + p.ImportPath + ": " + first)
		}
		switch {
		case p.ImportPath == mod:
			p.rel = "."
		case strings.HasPrefix(p.ImportPath, mod+"/"):
			p.rel = strings.TrimPrefix(p.ImportPath, mod+"/")
		default:
			return whole(p.ImportPath + " is not a package of " + mod)
		}
		byPath[p.ImportPath], byRel[p.rel] = p, p.ImportPath
	}
	code, tests := map[string]string{}, map[string]string{}
	for _, f := range changed {
		if path.Ext(f) != ".go" {
			return whole(f + " changed, which is not a Go file, and a test may read it")
		}
		ip, ok := byRel[path.Dir(f)]
		if !ok {
			return whole(f + " changed, in no package go list names, so no import reaches it")
		}
		into := code
		if strings.HasSuffix(f, "_test.go") {
			into = tests
		}
		if _, seen := into[ip]; !seen {
			into[ip] = f
		}
	}
	marks, err := marksOf(byPath, read)
	if err != nil {
		return whole(err.Error())
	}
	return affectedChosen(byPath, code, tests, marks)
}

// affectedChosen is the selection once the changed files are known: by the import graph, then the packages
// whose tests reach the root or build a program. Each package keeps the first reason it is chosen for.
func affectedChosen(byPath map[string]*affectedPackage, code, tests map[string]string, marks map[string]testMarks) []affectedLine {
	why := affectedWhy{}
	all := slices.Sorted(maps.Keys(byPath))
	reached := map[string]bool{}
	for _, ip := range slices.Sorted(maps.Keys(code)) {
		reached[ip] = true
		why.choose(ip, "a file of it changed: "+code[ip])
	}
	for _, ip := range slices.Sorted(maps.Keys(tests)) {
		why.choose(ip, "a test file of it changed: "+tests[ip])
	}
	why.dependents(byPath, all, code, reached)
	inGraph := graphChanged(programGraph(byPath), code)
	for _, ip := range all {
		m := marks[ip]
		switch {
		case m.root != "":
			why.choose(ip, "its tests reach the tree's root: "+m.root)
		case m.build != "" && m.every && len(code) > 0:
			why.choose(ip, "its tests build every package of the module ("+m.build+"), and Go code changed")
		case m.build != "" && inGraph != "":
			why.choose(ip, "its tests build a program ("+m.build+"), and "+inGraph)
		}
	}
	return why.lines(byPath)
}

// affectedWhy is each chosen package, by import path, with the first reason
// it was chosen for.
type affectedWhy map[string]string

// choose chooses ip for reason, unless it is chosen already.
func (w affectedWhy) choose(ip, reason string) {
	if _, ok := w[ip]; !ok {
		w[ip] = reason
	}
}

// dependents chooses each package that depends on changed code, marking it
// reached, and then each whose tests import a reached package.
func (w affectedWhy) dependents(byPath map[string]*affectedPackage, all []string, code map[string]string, reached map[string]bool) {
	for _, ip := range all {
		for _, d := range byPath[ip].Deps {
			if _, ok := code[d]; ok {
				reached[ip] = true
				w.choose(ip, "it depends on "+d+", which changed")
				break
			}
		}
	}
	for _, ip := range all {
		p := byPath[ip]
		for _, t := range slices.Concat(p.TestImports, p.XTestImports) {
			if t != ip && reached[t] {
				w.choose(ip, "its tests import "+t+", whose code holds a change")
				break
			}
		}
	}
}

// lines are the chosen packages as patterns go reads, sorted, each with why.
func (w affectedWhy) lines(byPath map[string]*affectedPackage) []affectedLine {
	var out []affectedLine
	for _, ip := range slices.Sorted(maps.Keys(w)) {
		pattern := "./" + byPath[ip].rel
		if byPath[ip].rel == "." {
			pattern = "."
		}
		out = append(out, affectedLine{pattern, w[ip]})
	}
	return out
}

// graphChanged says which changed package is in a program's import graph,
// and which program's, or "" when none is.
func graphChanged(graph, code map[string]string) string {
	for _, ip := range slices.Sorted(maps.Keys(code)) {
		if m, ok := graph[ip]; ok {
			return ip + ", in the import graph of " + m + ", changed"
		}
	}
	return ""
}

// programGraph is, for each package a main package of the module is built from, the first such main.
func programGraph(byPath map[string]*affectedPackage) map[string]string {
	graph := map[string]string{}
	for _, ip := range slices.Sorted(maps.Keys(byPath)) {
		p := byPath[ip]
		if p.Name != "main" {
			continue
		}
		for _, d := range append([]string{ip}, p.Deps...) {
			if _, ok := byPath[d]; ok {
				if _, seen := graph[d]; !seen {
					graph[d] = ip
				}
			}
		}
	}
	return graph
}

// testMarks is what a package's tests do beyond their imports: reach the tree's root, build a program, and
// build every package of the module. Each mark is where it was read.
type testMarks struct {
	root, build string
	every       bool
}

// affectedMarks are the marks of each package: of its own test files, else of a test helper its tests import
// (a package of the module whose own code imports testing), directly or through the helper's imports.
func affectedMarks(byPath map[string]*affectedPackage, read func(string) ([]byte, error)) (map[string]testMarks, error) {
	own, helper := map[string]testMarks{}, map[string]testMarks{}
	for ip, p := range byPath {
		m, err := filesMarks(p.rel, slices.Concat(p.TestGoFiles, p.XTestGoFiles), read)
		if err != nil {
			return nil, err
		}
		own[ip] = m
		if slices.Contains(p.Imports, "testing") {
			if helper[ip], err = filesMarks(p.rel, p.GoFiles, read); err != nil {
				return nil, err
			}
		}
	}
	out := map[string]testMarks{}
	for ip := range byPath {
		out[ip] = helperMarks(byPath, helper, ip, own[ip])
	}
	return out, nil
}

// helperMarks is m, the marks of ip's own test files, with what the test
// helpers its tests reach add: the first root reader and the first builder
// among ip, the packages its tests import and their dependencies, in import
// path order.
func helperMarks(byPath map[string]*affectedPackage, helper map[string]testMarks, ip string, m testMarks) testMarks {
	p := byPath[ip]
	reach := []string{ip}
	for _, t := range slices.Concat(p.TestImports, p.XTestImports) {
		if h, ok := byPath[t]; ok {
			reach = append(reach, t)
			reach = append(reach, h.Deps...)
		}
	}
	slices.Sort(reach)
	for _, h := range slices.Compact(reach) {
		hm := helper[h]
		if m.root == "" && hm.root != "" {
			m.root = "through the test helper " + h + ", " + hm.root
		}
		if m.build == "" && hm.build != "" {
			m.build, m.every = "through the test helper "+h+", "+hm.build, hm.every
		}
	}
	return m
}

// filesMarks are the marks of the files of the package at rel, the first of each kind.
func filesMarks(rel string, files []string, read func(string) ([]byte, error)) (testMarks, error) {
	var m testMarks
	for _, f := range files {
		name := path.Join(rel, f)
		src, err := read(name)
		if err != nil {
			return m, errors.New("could not read " + name + ", so its tests are not known: " + err.Error())
		}
		fm := fileMarks(name, src)
		if m.root == "" {
			m.root = fm.root
		}
		if m.build == "" {
			m.build, m.every = fm.build, fm.every
		}
	}
	return m, nil
}

// fileMarks are the marks of one Go file. A path that climbs (a string with a ".." element), git's top
// level, go's GOMOD or runtime.Caller reaches the root; the test kit's Build, BuildAt or Install, a call
// with a "build" or "install" argument, or a go build or go install in a string builds a program, and the
// file builds every package when it also holds "./...". A file that does not parse is read as one that
// reaches the root, so the selection fails toward more.
func fileMarks(name string, src []byte) testMarks {
	var m testMarks
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		m.root = name + " does not parse, so what it reads is not known"
		return m
	}
	r := markReader{name: name, fset: fset, kit: kitName(f)}
	ast.Inspect(f, r.node)
	r.m.every = r.m.build != "" && r.all
	return r.m
}

// kitName is the name file f gives the test kit's package, "" when it does not import it.
func kitName(f *ast.File) string {
	for _, imp := range f.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == testkitModule {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return "testkit"
		}
	}
	return ""
}

// markReader reads the marks of one file, node by node, keeping the first of each kind.
type markReader struct {
	name string
	fset *token.FileSet
	kit  string
	m    testMarks
	all  bool
}

// at is where n is, and what it does there.
func (r *markReader) at(n ast.Node, what string) string {
	return fmt.Sprintf("%s:%d %s", r.name, r.fset.Position(n.Pos()).Line, what)
}

// node reads one node for ast.Inspect, and always goes on into its children.
func (r *markReader) node(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.BasicLit:
		r.literal(n)
	case *ast.CallExpr:
		for _, a := range n.Args {
			if s, ok := stringValue(a); ok && r.m.build == "" && (s == "build" || s == "install") {
				r.m.build = r.at(n, "calls a program with "+strconv.Quote(s))
			}
		}
	case *ast.SelectorExpr:
		r.selector(n)
	}
	return true
}

// literal reads a string: a path that climbs, git's top level or go's GOMOD reaches the root, a go build
// line builds a program, and "./..." names every package.
func (r *markReader) literal(n *ast.BasicLit) {
	s, ok := stringValue(n)
	if !ok {
		return
	}
	if r.m.root == "" && (climbs(s) || s == "--show-toplevel" || s == "GOMOD") {
		r.m.root = r.at(n, "holds "+strconv.Quote(s))
	}
	if r.m.build == "" && goBuildText.MatchString(s) {
		r.m.build = r.at(n, "runs a go build or go install")
	}
	if s == "./..." {
		r.all = true
	}
}

// selector reads runtime.Caller, which finds a file's own path and so the root, and the test kit's Build,
// BuildAt and Install.
func (r *markReader) selector(n *ast.SelectorExpr) {
	x, ok := n.X.(*ast.Ident)
	if !ok {
		return
	}
	if r.m.root == "" && x.Name == "runtime" && n.Sel.Name == "Caller" {
		r.m.root = r.at(n, "calls runtime.Caller")
	}
	if r.m.build == "" && r.kit != "" && x.Name == r.kit && (strings.HasPrefix(n.Sel.Name, "Build") || n.Sel.Name == "Install") {
		r.m.build = r.at(n, "calls the test kit's "+n.Sel.Name)
	}
}

// stringValue is the value of a string literal, and whether n is one.
func stringValue(n ast.Expr) (string, bool) {
	lit, ok := n.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// climbs says whether s, read as a path in either separator, has a ".." element.
func climbs(s string) bool {
	return slices.Contains(strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '\\' }), "..")
}
