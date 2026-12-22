package internal

// The two path rows of lint/project.yml, held by plants (gates.plants.1):
// neither product code nor a test of host/fs resolves a path with
// filepath.EvalSymlinks, and a local path is not judged with path.IsAbs or
// path.Clean outside the files the exclusions name one by one.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"testing"
)

// The messages' opening words, as lint/project.yml writes them.
const (
	rowResolve = "arch.ports.24: a test of host/fs resolves a root with confine.Resolve"
	rowSlash   = "arch.ports.24: a local path is judged with filepath or confine"
)

// judgesSlashPaths is why a Go file counts as one that judges slash paths:
// its uses of path.IsAbs and path.Clean, in code and not in a comment.
func judgesSlashPaths(name string, body []byte) []string {
	f, err := parser.ParseFile(token.NewFileSet(), name, body, parser.SkipObjectResolution)
	if err != nil {
		return []string{"does not parse: " + err.Error()}
	}
	var why []string
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "path" && (sel.Sel.Name == "IsAbs" || sel.Sel.Name == "Clean") {
				why = append(why, "path."+sel.Sel.Name)
			}
		}
		return true
	})
	return why
}

// TestTheSlashPathRowSparesFilesByName: each Go file the exclusions spare
// uses path.IsAbs or path.Clean, and a new file beside any of them, a test or
// not, is not spared. A spared file whose last use goes leaves the list.
// Planted failure: an exclusion of a whole folder spares the new file, and
// one that names a file with no use is reported by that file's name.
func TestTheSlashPathRowSparesFilesByName(t *testing.T) {
	t.Parallel()
	rules := exclusions(t)
	repo := os.DirFS(root)
	uses, err := osFilesBy(repo, judgesSlashPaths)
	if err != nil {
		t.Fatal(err)
	}
	every, err := osFilesBy(repo, func(string, []byte) []string { return []string{"a Go file"} })
	if err != nil {
		t.Fatal(err)
	}
	folders := map[string]bool{}
	for file := range every {
		if !silenced(t, rules, file, rowSlash) {
			continue
		}
		folders[path.Dir(file)] = true
		if len(uses[file]) == 0 {
			t.Errorf("%s is spared the ban on path.IsAbs and path.Clean and uses neither: take it out of the exclusion in lint/project.yml", file)
		}
	}
	if len(folders) == 0 {
		t.Fatal("no spared file was read")
	}
	for folder := range folders {
		for _, name := range []string{"zz_new.go", "zz_new_test.go"} {
			if beside := path.Join(folder, name); silenced(t, rules, beside, rowSlash) {
				t.Errorf("%s would be spared the ban on path.IsAbs and path.Clean: name the files of %s one by one", beside, folder)
			}
		}
	}
}

// TestThePathRowsFireOnTheirPlants runs the pinned golangci-lint with the
// repository's .golangci.yml over a plant of each row and the spellings
// beside them that stay allowed.
// Planted failure: the plants are the failure; a row dropped, or an exclusion
// widened over a plant's file, leaves it unreported.
func TestThePathRowsFireOnTheirPlants(t *testing.T) {
	const (
		resolve = "\n\nimport \"path/filepath\"\n\n// Root resolves a root.\nfunc Root() (string, error) { return filepath.EvalSymlinks(\"a\") }\n"
		clean   = "\n\nimport \"path\"\n\n// Name cleans a path.\nfunc Name() string { return path.Clean(\"a\") }\n"
		isAbs   = "\n\nimport \"path\"\n\n// Name judges a path.\nfunc Name() bool { return path.IsAbs(\"a\") }\n"
		local   = "\n\nimport \"path/filepath\"\n\n// Local judges a path the system's way.\nfunc Local() bool { return filepath.IsAbs(filepath.Clean(\"a\")) }\n"
	)
	files, _ := osBanModule(t, nil)
	plants := []struct{ file, text, says string }{
		{"internal/host/fs/plant_test.go", "package fs" + strings.ReplaceAll(resolve, "Root", "root"), rowResolve},
		{"internal/host/tool/plant.go", "package tool" + clean, rowSlash},
		{"internal/host/git/plant.go", "package git" + isAbs, rowSlash},
		{"internal/host/sandbox/plant.go", "package sandbox" + clean, rowSlash},
		{"internal/core/api/plant.go", "package api" + isAbs, rowSlash},
		{"internal/core/proof/plant.go", "package proof" + clean, rowSlash},
		{"internal/apply/plant.go", "package apply" + isAbs, rowSlash},
		{"internal/port/testing/plant.go", "package testing" + clean, rowSlash},
		{"internal/host/fs/local.go", "package fs" + resolve, rowResolve},
	}
	for _, p := range plants {
		files[p.file] = p.text
	}
	allowed := map[string]string{
		"internal/core/proof/resolve_test.go": "package proof" + resolve,
		"internal/host/store/ok.go":           "package store" + local,
		"internal/core/proof/run.go":          "package proof" + strings.ReplaceAll(clean, "Name", "Run"),
		"internal/host/tool/trust.go":         "package tool" + strings.ReplaceAll(isAbs, "Name", "Trust"),
	}
	maps.Copy(files, allowed)
	out, ok := lint(t, pinnedLint(t), writeModule(t, files), exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=forbidigo", "--max-issues-per-linter=0", "--max-same-issues=0", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("no plant is reported:\n%s", out)
	}
	report := strings.Split(out, "\n")
	for _, p := range plants {
		if !slices.ContainsFunc(report, func(l string) bool { return strings.HasPrefix(l, p.file+":") && strings.Contains(l, p.says) }) {
			t.Errorf("the plant in %s is not reported with %q:\n%s", p.file, p.says, out)
		}
	}
	for file := range allowed {
		if slices.ContainsFunc(report, func(l string) bool {
			return strings.HasPrefix(l, file+":") && (strings.Contains(l, rowResolve) || strings.Contains(l, rowSlash))
		}) {
			t.Errorf("%s is reported by a path row, and its spelling is allowed there:\n%s", file, out)
		}
	}
}
