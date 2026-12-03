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
	found, err := gitStartsUnder(root)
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
	found, err := gitStartsUnder(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a/a_test.go:18", "a/a_test.go:19", "b/b_test.go:9"}; !slices.Equal(found, want) {
		t.Errorf("the guard named %q, want %q", found, want)
	}
}

// gitStartsUnder walks the test files below root, a package to a folder, and
// answers each git start gitStarts finds, as file:line, the files' paths
// relative to root and sorted.
func gitStartsUnder(root string) ([]string, error) {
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
		starts, err := gitStarts(paths)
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
