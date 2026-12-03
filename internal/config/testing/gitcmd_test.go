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

// TestNoTestStartsGitButThroughGitCommand: no test file of the module calls
// os/exec's Command or CommandContext with "git" itself, so every git a test
// starts has auto gc and maintenance off, and a new helper cannot leave them on.
// Planted failure: exec.CommandContext(ctx, "git", "commit") in a test helper
// is named.
func TestNoTestStartsGitButThroughGitCommand(t *testing.T) {
	t.Parallel()
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		calls, err := gitStarts(path)
		for _, line := range calls {
			found = append(found, rel+":"+strconv.Itoa(line))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("these test files start git through os/exec, not configtest.GitCommand, so git's auto gc and maintenance stay on:\n%s", strings.Join(found, "\n"))
	}
}

// gitStarts answers the lines of path where os/exec's Command or
// CommandContext is called with "git" as the program.
func gitStarts(path string) ([]int, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	name := ""
	for _, imp := range f.Imports {
		if imp.Path.Value == `"os/exec"` {
			name = "exec"
			if imp.Name != nil {
				name = imp.Name.Name
			}
		}
	}
	if name == "" {
		return nil, nil
	}
	var lines []int
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); !ok || id.Name != name {
			return true
		}
		at := map[string]int{"Command": 0, "CommandContext": 1}
		i, ok := at[sel.Sel.Name]
		if !ok || len(call.Args) <= i {
			return true
		}
		if lit, ok := call.Args[i].(*ast.BasicLit); ok && lit.Kind == token.STRING && lit.Value == `"git"` {
			lines = append(lines, fset.Position(call.Pos()).Line)
		}
		return true
	})
	return lines, nil
}
