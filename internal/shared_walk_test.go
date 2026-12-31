package internal

// The walk-fs row of gate/shared.json, held by plants (gates.plants.1): its
// ban fires in a package the row does not allow, and each package it allows
// still walks an fs.FS itself (arch.shared.8).

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/layers"
)

// walkFSRow is the row, from the committed registry.
func walkFSRow(t *testing.T) layers.Capability {
	t.Helper()
	s, _ := sharedRegistry(t)
	i := slices.IndexFunc(s.Rows, func(c layers.Capability) bool { return c.Name == "walk-fs" })
	if i < 0 {
		t.Fatal("gate/shared.json holds no walk-fs row")
	}
	return s.Rows[i]
}

// walksAnFS is why a Go file counts as one that walks an fs.FS: its uses of
// io/fs's WalkDir, under whatever name the file imports io/fs by.
func walksAnFS(name string, body []byte) []string {
	f, err := parser.ParseFile(token.NewFileSet(), name, body, parser.SkipObjectResolution)
	if err != nil {
		return []string{"does not parse: " + err.Error()}
	}
	as := ""
	for _, im := range f.Imports {
		if p, err := strconv.Unquote(im.Path.Value); err == nil && p == "io/fs" {
			as = "fs"
			if im.Name != nil {
				as = im.Name.Name
			}
		}
	}
	var why []string
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && as != "" && x.Name == as && sel.Sel.Name == "WalkDir" {
				why = append(why, "fs.WalkDir")
			}
		}
		return true
	})
	return why
}

// TestTheWalkFSRowAllowsOnlyPackagesThatWalk: each package the row allows
// holds a file, no test, that calls fs.WalkDir, so an allowance leaves the
// list with the package's last walk.
// Planted failure: a package allowed with no walk in it is reported by name.
func TestTheWalkFSRowAllowsOnlyPackagesThatWalk(t *testing.T) {
	t.Parallel()
	uses, err := osFilesBy(os.DirFS(root), walksAnFS)
	if err != nil {
		t.Fatal(err)
	}
	walks := map[string]bool{}
	for file := range uses {
		if !strings.HasSuffix(file, "_test.go") {
			walks[path.Dir(file)] = true
		}
	}
	row := walkFSRow(t)
	if !walks[row.Owner] {
		t.Errorf("%s owns the row and no walk was read in it", row.Owner)
	}
	for _, a := range row.Allow {
		if !walks[a.Package] {
			t.Errorf("%s is allowed fs.WalkDir and no file of it calls it: take it out of the walk-fs row in gate/shared.json, and lower shared_allowances in gate/baselines.yaml", a.Package)
		}
	}
}

// TestTheWalkFSBanFiresOutsideItsPackages runs the pinned golangci-lint with
// the repository's .golangci.yml over a walk of an fs.FS in a package the row
// does not allow, in a folder below one it does, under another import name and
// in a test file the row does not name, and over one in the owner, in each
// allowed package and in a test file it names.
// Planted failure: the plants are the failure; the row turned back to later,
// or an exclusion widened over a plant's file, leaves it unreported.
func TestTheWalkFSBanFiresOutsideItsPackages(t *testing.T) {
	const (
		says = "arch.shared.8: walk-fs belongs to internal/host/fs; use its Tree.List"
		body = "\n\nimport \"io/fs\"\n\n// Walk walks a tree.\nfunc Walk(f fs.FS, each fs.WalkDirFunc) error { return fs.WalkDir(f, \".\", each) }\n"
	)
	row := walkFSRow(t)
	files, _ := osBanModule(t, nil)
	plants := []string{"internal/apply/plant.go", "internal/core/api/below/plant.go", "internal/host/git/plant.go", "internal/apply/walk_test.go"}
	files[plants[0]] = "package apply" + body
	files[plants[1]] = "package below" + body
	files[plants[2]] = "package git" + strings.ReplaceAll(strings.ReplaceAll(body, "fs.", "iofs."), "import ", "import iofs ")
	testBody := strings.ReplaceAll(body, "Walk(f", "walk(f") + "\nvar _ = walk\n"
	files[plants[3]] = "package apply" + testBody
	named := row.Tests.Files[0].Path
	if strings.HasPrefix(named, "cmd/") {
		files[named] = "package main" + testBody + "\nfunc main() {}\n"
	} else {
		files[named] = "package " + path.Base(path.Dir(named)) + testBody
	}
	allowed := []string{named}
	for _, pkg := range append([]string{row.Owner}, allowedPackages(row)...) {
		name := path.Base(pkg)
		if strings.HasPrefix(pkg, "cmd/") {
			name = "main"
		}
		file := pkg + "/walk.go"
		files[file] = "package " + name + body
		if name == "main" {
			files[file] += "\nfunc main() {}\n"
		}
		allowed = append(allowed, file)
	}
	out, ok := lint(t, pinnedLint(t), writeModule(t, files), exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=forbidigo", "--max-issues-per-linter=0", "--max-same-issues=0", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("no plant is reported:\n%s", out)
	}
	reported := func(file string) bool {
		return slices.ContainsFunc(strings.Split(out, "\n"), func(l string) bool {
			return strings.HasPrefix(l, file+":") && strings.Contains(l, says)
		})
	}
	for _, file := range plants {
		if !reported(file) {
			t.Errorf("the walk in %s is not reported with %q:\n%s", file, says, out)
		}
	}
	for _, file := range allowed {
		if reported(file) {
			t.Errorf("the walk in %s is reported, and the row allows it there:\n%s", file, out)
		}
	}
}

// allowedPackages is the packages a row allows beside its owner.
func allowedPackages(c layers.Capability) []string {
	out := make([]string, 0, len(c.Allow))
	for _, a := range c.Allow {
		out = append(out, a.Package)
	}
	return out
}
