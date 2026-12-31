package configtest

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestGitRunRunsGitWithAutoGCAndMaintenanceOff: the git GitRun starts reads
// gc.auto as 0 and maintenance.auto as false, with no configuration of the
// host's, so a commit, merge or fetch a test runs leaves no detached gc or
// maintenance behind it. Planted failure: GitPiped with no -c flags reads no
// value.
func TestGitRunRunsGitWithAutoGCAndMaintenanceOff(t *testing.T) {
	t.Parallel()
	env := append(Inherited(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	for key, want := range map[string]string{"gc.auto": "0", "maintenance.auto": "false"} {
		out, errOut, code, err := GitRun(t, testenv.TempDir(t), env, "config", "--get", key)
		if got := strings.TrimSpace(string(out)); err != nil || code != 0 || got != want {
			t.Errorf("git config --get %s through GitRun = %q, exit %d, %v: %s; want %q", key, got, code, err, errOut, want)
		}
	}
}

// TestGitPipedGivesGitItsInputAndHandsOnItsOutput: git reads Pipes.Stdin, and
// Pipes.Stdout is given exactly the stdout GitPiped answers, so a server a test
// plays can answer its client while git writes. Planted failure: a GitPiped
// that drops p reads nothing and hands on nothing.
func TestGitPipedGivesGitItsInputAndHandsOnItsOutput(t *testing.T) {
	t.Parallel()
	env := append(Inherited(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	var handed bytes.Buffer
	out, errOut, code, err := GitPiped(t, testenv.TempDir(t), env, Pipes{Stdin: strings.NewReader("a\n"), Stdout: &handed}, "hash-object", "--stdin")
	if err != nil || code != 0 {
		t.Fatalf("git hash-object --stdin: exit %d, %v: %s", code, err, errOut)
	}
	// The blob "a\n" is the same object in every repository, of every git.
	if got, want := strings.TrimSpace(string(out)), "78981922613b2afb6025042ff6bd878ac1994e85"; got != want {
		t.Errorf("git hash-object of a\\n through GitPiped = %q, want %q", got, want)
	}
	if !bytes.Equal(handed.Bytes(), out) {
		t.Errorf("Pipes.Stdout was given %q, GitPiped answered %q", handed.Bytes(), out)
	}
}

// TestNoTestStartsGitThroughOsExec: no test file of the module starts git
// through os/exec, so every git a test starts runs through GitRun, GitPiped
// or MustGit, with auto gc and maintenance off, as a tree go-proc kills whole.
// gitStarts says what a start is, and TestTheGitGuardNamesEachPlantedStart is
// its plant.
func TestNoTestStartsGitThroughOsExec(t *testing.T) {
	t.Parallel()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	found, err := underRoot(root, gitStarts)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("these test files start git through os/exec, not configtest.GitRun, GitPiped or MustGit:\n%s", strings.Join(found, "\n"))
	}
}

// TestTheGitGuardNamesEachPlantedStart is the guard's plant: in a scratch
// module, a direct exec.Command of "git", a call of a helper that hands its
// program parameter to os/exec with "git", the same helper with
// configtest.Git(t), exec.Command of gittest.GitPath(t) and an aliased
// os/exec's CommandContext of "git" are each named at their line; the helper
// with another program, a "git" that is no program and a MustGit are not.
func TestTheGitGuardNamesEachPlantedStart(t *testing.T) {
	t.Parallel()
	root := testenv.TempDir(t)
	files := map[string]string{
		"go.mod": "module example.test/plant\n",
		"a/a_test.go": `package a

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

func inDir(dir, name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.Dir = dir
	return c
}

func TestA(t *testing.T) {
	_ = exec.Command("git", "commit")
	_ = inDir(".", "git", "ls-files")
	_ = inDir(".", configtest.Git(t), "status")
	_ = exec.Command(gittest.GitPath(t), "log")
	_ = inDir(".", "go", "vet")
	_ = filepath.Join("bin", "git")
	_ = configtest.MustGit(t, ".", nil, "status")
}
`,
		"b/b_test.go": `package b

import (
	run "os/exec"
	"testing"
)

func TestB(t *testing.T) {
	_ = run.CommandContext(t.Context(), "git", "fetch")
}
`,
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, err := underRoot(root, gitStarts)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a/a_test.go:19", "a/a_test.go:20", "a/a_test.go:21", "a/a_test.go:22", "b/b_test.go:9"}; !slices.Equal(found, want) {
		t.Errorf("the guard named %q, want %q", found, want)
	}
}

// underRoot walks the test files below root, a package to a folder, and
// answers each call find finds in a package's files, as file:line, the files'
// paths relative to root and sorted.
func underRoot(root string, find func(paths []string) ([]start, error)) ([]string, error) {
	byDir := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), "_test.go") {
			byDir[filepath.Dir(path)] = append(byDir[filepath.Dir(path)], path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var found []string
	for _, paths := range byDir {
		starts, err := find(paths)
		if err != nil {
			return nil, err
		}
		for _, s := range starts {
			rel, err := filepath.Rel(root, s.file)
			if err != nil {
				return nil, err
			}
			found = append(found, filepath.ToSlash(rel)+":"+strconv.Itoa(s.line))
		}
	}
	slices.Sort(found)
	return found, nil
}

// start is a call that starts git, at its file and line.
type start struct {
	file string
	line int
}

// parsed is one test file: its path, its syntax and the name it gives
// os/exec ("" when it imports none).
type parsed struct {
	path string
	file *ast.File
	exec string
}

// gitStarts answers the calls in the test files paths, one package's, that
// start git through os/exec: its Command or CommandContext with git as the
// program, and a call of a function of the package that hands one of its
// parameters to them as the program (a runner, such as inRoot(env, name,
// args...)), with git there. Git is the string "git" or a call of a function
// named Git or GitPath (configtest.Git, gittest.GitPath, testenv.GitPath).
// What it cannot see: a runner's runner, a method or a function value that
// starts a program it is handed, a git held in a variable, and a start in a
// file that is not a test file; no test of the module starts git in any of
// these ways.
func gitStarts(paths []string) ([]start, error) {
	fset := token.NewFileSet()
	files := make([]parsed, 0, len(paths))
	for _, p := range paths {
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		pf := parsed{path: p, file: f}
		for _, imp := range f.Imports {
			if imp.Path.Value == `"os/exec"` {
				pf.exec = "exec"
				if imp.Name != nil {
					pf.exec = imp.Name.Name
				}
			}
		}
		files = append(files, pf)
	}
	runners := runnersOf(files)
	var out []start
	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			i, ok := execProgram(call, pf.exec)
			if !ok {
				id, isIdent := call.Fun.(*ast.Ident)
				if !isIdent {
					return true
				}
				if i, ok = runners[id.Name]; !ok {
					return true
				}
			}
			if len(call.Args) <= i || !isGit(call.Args[i]) {
				return true
			}
			out = append(out, start{pf.path, fset.Position(call.Pos()).Line})
			return true
		})
	}
	return out, nil
}

// runnersOf are the functions of files (no method) that hand one of their
// parameters to os/exec's Command or CommandContext as the program, each with
// that parameter's place.
func runnersOf(files []parsed) map[string]int {
	runners := map[string]int{}
	for _, pf := range files {
		if pf.exec == "" {
			continue
		}
		for _, decl := range pf.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil {
				continue
			}
			params := paramNames(fn.Type)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				i, ok := execProgram(call, pf.exec)
				if !ok || len(call.Args) <= i {
					return true
				}
				if id, ok := call.Args[i].(*ast.Ident); ok {
					if at := slices.Index(params, id.Name); at >= 0 {
						runners[fn.Name.Name] = at
					}
				}
				return true
			})
		}
	}
	return runners
}

// execProgram is the place of the program among the arguments of call when
// call is os/exec's Command (0) or CommandContext (1), os/exec named name.
func execProgram(call *ast.CallExpr, name string) (int, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if name == "" || !ok {
		return 0, false
	}
	if id, ok := sel.X.(*ast.Ident); !ok || id.Name != name {
		return 0, false
	}
	i, ok := map[string]int{"Command": 0, "CommandContext": 1}[sel.Sel.Name]
	return i, ok
}

// paramNames are the names of fn's parameters in order, "" for one unnamed.
func paramNames(fn *ast.FuncType) []string {
	var names []string
	for _, f := range fn.Params.List {
		if len(f.Names) == 0 {
			names = append(names, "")
		}
		for _, n := range f.Names {
			names = append(names, n.Name)
		}
	}
	return names
}

// isGit is whether e names git as a program: the string "git", or a call of a
// function named Git or GitPath, by any import name.
func isGit(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		return e.Kind == token.STRING && e.Value == `"git"`
	case *ast.CallExpr:
		name, _ := calledName(e)
		return name == "Git" || name == "GitPath"
	}
	return false
}

// TestNoTestMakesARepositoryItLeavesLoud: every repository a test file of the
// module makes by a raw git init or clone has gc.auto and maintenance.auto set
// through gittest.SetConfig later in the same function, so the product's own
// git in it runs no auto gc or maintenance. gittest's Init, Repo, Clone and
// Pair write both keys themselves. loudRepos says what a making is, and
// TestTheQuietGuardNamesEachPlantedRepository is its plant.
func TestNoTestMakesARepositoryItLeavesLoud(t *testing.T) {
	t.Parallel()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	found, err := underRoot(root, loudRepos)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("these test files make a repository by a raw init or clone with no gittest.SetConfig of gc.auto and maintenance.auto after, so the product's git in it keeps auto gc and maintenance on:\n%s", strings.Join(found, "\n"))
	}
}

// TestTheQuietGuardNamesEachPlantedRepository is the quiet guard's plant: in a
// scratch module, a clone through a helper that calls a helper that calls
// MustGit, with no SetConfig after, an init by MustGit itself, and an init
// that SetConfig follows for gc.auto alone, twice, and an init by GitWithin
// are named at their line; an
// init through the same helper that both keys follow, in either order,
// gittest's Repo and Pair, and an "init" handed to a function that starts no
// git are not.
func TestTheQuietGuardNamesEachPlantedRepository(t *testing.T) {
	t.Parallel()
	root := testenv.TempDir(t)
	files := map[string]string{
		"go.mod": "module example.test/plant\n",
		"a/a_test.go": `package a

import (
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

func run(t *testing.T, args ...string) { _ = configtest.MustGit(t, ".", nil, args...) }

func gitIn(t *testing.T, dir string, args ...string) { run(t, append([]string{"-C", dir}, args...)...) }

func journal(args ...string) {}

func TestA(t *testing.T) {
	gitIn(t, "o", "init", "-q")
	gittest.SetConfig(t, "o", "maintenance.auto", "false")
	gittest.SetConfig(t, "o", "gc.auto", "0")
	gitIn(t, "c", "clone", "-q", "o", ".")
	_ = configtest.MustGit(t, ".", nil, "init")
	journal("init", "--apply")
	r := gittest.Repo(t, nil, nil)
	a, b := gittest.Pair(t)
	_, _, _ = r, a, b
}

func TestB(t *testing.T) {
	gitIn(t, "p", "init")
	gittest.SetConfig(t, "p", "gc.auto", "0")
	gittest.SetConfig(t, "p", "gc.auto", "0")
	_, _, _, _ = configtest.GitWithin(t, ".", nil, 0, "init")
}
`,
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, err := underRoot(root, loudRepos)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a/a_test.go:20", "a/a_test.go:21", "a/a_test.go:29", "a/a_test.go:32"}; !slices.Equal(found, want) {
		t.Errorf("the quiet guard named %q, want %q", found, want)
	}
}

// loudRepos answers the calls in the test files paths, one package's, that
// make a repository by a raw init or clone that no later gittest.SetConfig of
// both keys whose local values keep git's own work off after a write, gc.auto
// and maintenance.auto, in the same function declaration quiets. A making is
// a call of a git runner (isGitRunner), or of a function of the package that
// calls one or calls such a function (a helper such as git(t, dir, args...)),
// with "init" or "clone" among its arguments. gittest's own constructors are not makings:
// they write both keys. A SetConfig of both keys, in either order, quiets the
// latest making before it that none has quieted, and a making between the two
// starts the count again. What it cannot see: a making through a method or a
// function value, an "init" or a key held in a variable, and a SetConfig that
// names another repository than the one made.
func loudRepos(paths []string) ([]start, error) {
	fset := token.NewFileSet()
	var files []*ast.File
	for _, p := range paths {
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	starters := gitHelpers(files)
	quietKeys := []string{`"gc.auto"`, `"maintenance.auto"`}
	var out []start
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var loud []token.Pos
			set := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name, local := calledName(call)
				switch {
				case isGittest(call, "SetConfig") && len(call.Args) == 4:
					if key, ok := call.Args[2].(*ast.BasicLit); ok && slices.Contains(quietKeys, key.Value) {
						set[key.Value] = true
					}
					if len(set) == len(quietKeys) {
						clear(set)
						if len(loud) > 0 {
							loud = loud[:len(loud)-1]
						}
					}
				case (isGitRunner(name) || local && starters[name]) && slices.ContainsFunc(call.Args, isMaking):
					loud = append(loud, call.Pos())
					clear(set)
				}
				return true
			})
			for _, p := range loud {
				pos := fset.Position(p)
				out = append(out, start{pos.Filename, pos.Line})
			}
		}
	}
	return out, nil
}

// isGitRunner is whether name is one of configtest's git runners, GitRun,
// GitWithin, GitPiped or MustGit.
func isGitRunner(name string) bool {
	return name == "GitRun" || name == "GitWithin" || name == "GitPiped" || name == "MustGit"
}

// gitHelpers are the functions of files (no method) that call a git runner,
// or call a function that is one of them, to any depth.
func gitHelpers(files []*ast.File) map[string]bool {
	calls := map[string][]string{}
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if name, local := calledName(call); local || isGitRunner(name) {
						calls[fn.Name.Name] = append(calls[fn.Name.Name], name)
					}
				}
				return true
			})
		}
	}
	helpers := map[string]bool{}
	for grew := true; grew; {
		grew = false
		for fn, callees := range calls {
			if !helpers[fn] && slices.ContainsFunc(callees, func(c string) bool { return isGitRunner(c) || helpers[c] }) {
				helpers[fn], grew = true, true
			}
		}
	}
	return helpers
}

// calledName is the name call calls and whether it is a bare identifier, a
// function of the package (or configtest's own inside configtest).
func calledName(call *ast.CallExpr) (string, bool) {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name, true
	case *ast.SelectorExpr:
		return f.Sel.Name, false
	}
	return "", false
}

// isGittest is whether call is gittest's function name.
func isGittest(call *ast.CallExpr, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "gittest"
}

// isMaking is whether e is the string "init" or "clone".
func isMaking(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && (lit.Value == `"init"` || lit.Value == `"clone"`)
}
