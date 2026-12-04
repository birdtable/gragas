package configtest

import (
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
)

// TestGitCommandRunsGitWithAutoGCAndMaintenanceOff: the git GitCommand starts
// reads gc.auto as 0 and maintenance.auto as false, with no configuration of the
// host's, so a commit, merge or fetch a test runs leaves no detached gc or
// maintenance behind it. Planted failure: GitArgs with no flags reads no value.
func TestGitCommandRunsGitWithAutoGCAndMaintenanceOff(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{"gc.auto": "0", "maintenance.auto": "false"} {
		cmd := GitCommand(t.Context(), "config", "--get", key)
		cmd.Dir = t.TempDir()
		cmd.Env = append(Inherited(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.Output()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("git config --get %s through GitCommand = %q, %v; want %q", key, got, err, want)
		}
	}
	if got := GitArgs("commit", "-q"); !slices.Equal(got, []string{"-c", "gc.auto=0", "-c", "maintenance.auto=false", "commit", "-q"}) {
		t.Errorf("GitArgs(commit, -q) = %q, want the two -c flags first and the arguments after", got)
	}
}

// TestNoTestStartsGitButThroughGitCommand: no test file of the module starts
// git without GitArgs, so every git a test starts has auto gc and maintenance
// off, and a new helper cannot leave them on. gitStarts says what a start is,
// and TestTheGitGuardNamesEachPlantedStart is its plant.
func TestNoTestStartsGitButThroughGitCommand(t *testing.T) {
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
		t.Errorf("these test files start git without configtest.GitCommand or GitArgs, so git's auto gc and maintenance stay on:\n%s", strings.Join(found, "\n"))
	}
}

// TestTheGitGuardNamesEachPlantedStart is the guard's plant: in a scratch
// module, a direct exec.Command of git, an aliased os/exec's CommandContext of
// git and a call of a helper that hands its program parameter to os/exec, with
// "git", are each named at their line; the same helper and exec.Command with
// GitArgs among the arguments, the helper with another program and a "git"
// that is no program are not.
func TestTheGitGuardNamesEachPlantedStart(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/plant\n",
		"a/a_test.go": `package a

import (
	"os/exec"
	"path/filepath"
	"testing"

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
	_ = inDir(".", "git", configtest.GitArgs("ls-files")...)
	_ = exec.Command("git", configtest.GitArgs("status")...)
	_ = inDir(".", "go", "vet")
	_ = filepath.Join("bin", "git")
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
	if want := []string{"a/a_test.go:18", "a/a_test.go:19", "b/b_test.go:9"}; !slices.Equal(found, want) {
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
// start git with no GitArgs among their arguments: os/exec's Command or
// CommandContext with the program "git", and a call of a function of the
// package that hands one of its parameters to them as the program (a runner,
// such as inRoot(env, name, args...)), with "git" there. A call with
// configtest.GitArgs(...), by any import name, as an argument is routed. What
// it cannot see: a runner's runner, a method or a function value that starts a
// program it is handed, a "git" held in a variable, and a start in a file that
// is not a test file; no test of the module starts git in any of these ways.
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
			if len(call.Args) <= i || !isGit(call.Args[i]) || slices.ContainsFunc(call.Args, isGitArgs) {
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

// isGit is whether e is the string "git".
func isGit(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && lit.Value == `"git"`
}

// isGitArgs is whether e is a call of GitArgs, configtest's by any import
// name, or its own inside configtest.
func isGitArgs(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	switch f := call.Fun.(type) {
	case *ast.SelectorExpr:
		return f.Sel.Name == "GitArgs"
	case *ast.Ident:
		return f.Name == "GitArgs"
	}
	return false
}

// TestQuietRepoWritesTheRepositorysOwnConfiguration: after QuietRepo, the
// repository's local configuration file alone holds gc.auto 0 and
// maintenance.auto false, so a git the product starts there, with none of
// GitArgs' flags, runs no auto gc or maintenance either. Planted failure: a
// QuietRepo that writes nothing leaves --local with no value.
func TestQuietRepoWritesTheRepositorysOwnConfiguration(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if out, err := GitCommand(t.Context(), "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	QuietRepo(t, dir)
	for key, want := range map[string]string{"gc.auto": "0", "maintenance.auto": "false"} {
		// --local reads the repository's file alone, never GitCommand's -c flags.
		out, err := GitCommand(t.Context(), "-C", dir, "config", "--local", "--get", key).Output()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("git config --local --get %s after QuietRepo = %q, %v; want %q", key, got, err, want)
		}
	}
}

// TestNoTestMakesARepositoryItLeavesLoud: every repository a test file of the
// module makes, by a git init or clone or by gittest, is quieted by a
// QuietRepo later in the same function, so the product's own git in it runs no
// auto gc or maintenance. loudRepos says what a making is, and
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
		t.Errorf("these test files make a repository with no configtest.QuietRepo after, so the product's git in it keeps auto gc and maintenance on:\n%s", strings.Join(found, "\n"))
	}
}

// TestTheQuietGuardNamesEachPlantedRepository is the quiet guard's plant: in a
// scratch module, a clone through a helper that calls a helper that calls
// GitCommand, with no QuietRepo after, an init by GitCommand itself and a
// gittest.Pair that one QuietRepo follows are named at their line; an init
// through the same helper that QuietRepo follows, a quieted gittest.Repo and an
// "init" handed to a function that starts no git are not.
func TestTheQuietGuardNamesEachPlantedRepository(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.test/plant\n",
		"a/a_test.go": `package a

import (
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

func run(t *testing.T, args ...string) { _ = configtest.GitCommand(t.Context(), args...) }

func gitIn(t *testing.T, dir string, args ...string) { run(t, append([]string{"-C", dir}, args...)...) }

func journal(args ...string) {}

func TestA(t *testing.T) {
	gitIn(t, "o", "init", "-q")
	configtest.QuietRepo(t, "o")
	gitIn(t, "c", "clone", "-q", "o", ".")
	_ = configtest.GitCommand(t.Context(), "init")
	journal("init", "--apply")
	r := gittest.Repo(t, nil, nil)
	configtest.QuietRepo(t, r)
}

func TestB(t *testing.T) {
	a, b := gittest.Pair(t)
	configtest.QuietRepo(t, a)
	_ = b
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
	if want := []string{"a/a_test.go:19", "a/a_test.go:20", "a/a_test.go:27"}; !slices.Equal(found, want) {
		t.Errorf("the quiet guard named %q, want %q", found, want)
	}
}

// loudRepos answers the calls in the test files paths, one package's, that
// make a repository no later QuietRepo of the same function declaration
// quiets. A making is a call of GitCommand or GitArgs, or of a function of the
// package that calls either or calls such a function (a helper such as
// git(t, dir, args...)), with "init" or "clone" among its arguments; or
// gittest's Repo, one repository, or Pair, two. Each QuietRepo quiets the
// latest making before it that none has quieted. What it cannot see: a making
// through a method or a function value, an "init" held in a variable, and a
// QuietRepo that names another repository than the one made; a Pair left loud
// is named once for each of its repositories.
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
	var out []start
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var loud []token.Pos
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name, local := calledName(call)
				switch {
				case name == "QuietRepo":
					if len(loud) > 0 {
						loud = loud[:len(loud)-1]
					}
				case isGittest(call, "Repo"):
					loud = append(loud, call.Pos())
				case isGittest(call, "Pair"):
					loud = append(loud, call.Pos(), call.Pos())
				case (name == "GitCommand" || name == "GitArgs" || local && starters[name]) && slices.ContainsFunc(call.Args, isMaking):
					loud = append(loud, call.Pos())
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

// gitHelpers are the functions of files (no method) that call GitCommand or
// GitArgs, or call a function that is one of them, to any depth.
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
					if name, local := calledName(call); local || name == "GitCommand" || name == "GitArgs" {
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
			if !helpers[fn] && slices.ContainsFunc(callees, func(c string) bool { return c == "GitCommand" || c == "GitArgs" || helpers[c] }) {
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
