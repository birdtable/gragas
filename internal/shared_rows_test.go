package internal

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/layers"
)

// stdUnder is the first standard package at or below imp, the one a plant
// imports: a row may deny a whole family by its prefix (compress), which is
// no package of its own.
func stdUnder(t *testing.T, imp string) string {
	t.Helper()
	var first string
	err := golist(func(dec *json.Decoder) error {
		var p struct{ ImportPath string }
		if err := dec.Decode(&p); err != nil {
			return err
		}
		if first == "" {
			first = p.ImportPath
		}
		return nil
	}, "-json=ImportPath", "--", imp+"/...")
	if err != nil || first == "" {
		t.Fatalf("no standard package is at or below %s: %v", imp, err)
	}
	return first
}

// mainFile is a file of package main that imports imp and uses nothing of it.
func mainFile(imp string, withMain bool) string {
	body := "package main\n\nimport _ \"" + imp + "\"\n"
	if withMain {
		body += "\nfunc main() {}\n"
	}
	return body
}

// TestEachSharedImportRowIsRedOutsideItsOwner: for each row of gate/shared.json
// that is banned and denies an import, a product file of a package that is
// neither the owner nor allowed, importing it, is refused with the row's
// message. The owner's own file and each allowed package's file pass, and a
// test file passes where the row spares test files. The control
// is the same module without the plant, so the lint is running and reading
// the rows. Risk: a family whose ban renders and stops nothing, or one that
// stops its owner.
func TestEachSharedImportRowIsRedOutsideItsOwner(t *testing.T) {
	t.Parallel()
	s, tb := sharedRegistry(t)
	var rows []layers.Capability
	for _, c := range s.Rows {
		for _, pr := range c.Primitives {
			if c.Banned() && pr.Import != "" {
				rows = append(rows, c)
				break
			}
		}
	}
	if len(rows) == 0 {
		t.Fatal("no banned row of gate/shared.json denies an import, so nothing is planted")
	}
	bin := pinnedLint(t)
	depguard := func() *exec.Cmd {
		return exec.CommandContext(t.Context(), "golangci-lint", "run", "--allow-parallel-runners", "--default=none", "--enable=depguard", "./...")
	}
	const outside = "cmd/gragas-docs"
	for _, c := range rows {
		for _, pr := range c.Primitives {
			if pr.Import == "" {
				continue
			}
			imp := stdUnder(t, pr.Import)
			t.Run(c.Name+" "+imp, func(t *testing.T) {
				if c.Owner == outside || slices.ContainsFunc(c.Allow, func(a layers.Allowance) bool { return a.Package == outside }) {
					t.Fatalf("%s owns or is allowed %s, so it cannot stand outside", outside, c.Name)
				}
				files := map[string]string{
					".golangci.yml":      lintConfig(t),
					"go.mod":             "module " + tb.Module + "\n\ngo 1.23.0\n",
					c.Owner + "/own.go":  mainFile(imp, true),
					outside + "/main.go": "package main\n\nfunc main() {}\n",
				}
				for _, a := range c.Allow {
					files[a.Package+"/allowed.go"] = mainFile(imp, true)
				}
				if c.Tests != nil {
					files[outside+"/spared_test.go"] = mainFile(imp, false)
				}
				if out, ok := lint(t, bin, writeModule(t, files), depguard()); !ok {
					t.Fatalf("the owner, the allowed packages and the spared test file importing %s are refused:\n%s", imp, out)
				}
				files[outside+"/plant.go"] = mainFile(imp, false)
				out, ok := lint(t, bin, writeModule(t, files), depguard())
				says := layers.SharedRule + ": " + c.Name + " belongs to " + c.Owner
				if ok || !strings.Contains(out, outside+"/plant.go") || !strings.Contains(out, says) || strings.Contains(out, "spared_test.go") {
					t.Errorf("a product file of %s importing %s gave ok=%v, want it refused saying %q and the test file spared:\n%s", outside, imp, ok, says, out)
				}
				delete(files, outside+"/plant.go")
				files[outside+"/plant_test.go"] = mainFile(imp, false)
				delete(files, outside+"/spared_test.go")
				out, ok = lint(t, bin, writeModule(t, files), depguard())
				if c.Tests == nil && (ok || !strings.Contains(out, outside+"/plant_test.go") || !strings.Contains(out, says)) {
					t.Errorf("a test file of %s importing %s gave ok=%v, want it refused saying %q, as no row spares a test file:\n%s", outside, imp, ok, says, out)
				}
			})
		}
	}
}

// namesAType is whether name is a type of the package at path, as the
// package's files for linux declare it, and fails the test when they declare
// no name of that spelling. A plant names a type in a declaration and any
// other export as a value: io.LimitedReader is a type, sha256.New a function.
func namesAType(t *testing.T, path, name string) bool {
	t.Helper()
	var p struct {
		Dir     string
		GoFiles []string
	}
	err := golistOn([]string{"GOOS=linux"}, func(dec *json.Decoder) error { return dec.Decode(&p) }, "-json=Dir,GoFiles", "--", path)
	if err != nil || p.Dir == "" {
		t.Fatalf("go list does not find %s for linux: %v", path, err)
	}
	fset := token.NewFileSet()
	for _, f := range p.GoFiles {
		file, err := parser.ParseFile(fset, filepath.Join(p.Dir, f), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.Name == name {
					return false
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						if s.Name.Name == name {
							return true
						}
					case *ast.ValueSpec:
						if slices.ContainsFunc(s.Names, func(n *ast.Ident) bool { return n.Name == name }) {
							return false
						}
					}
				}
			}
		}
	}
	t.Fatalf("%s declares no %s for linux, so nothing names it", path, name)
	return false
}

// callFile is a file of package main that imports path and names its export
// name, as a type when isType says so and as a value otherwise, calling
// nothing.
func callFile(path, name string, isType, withMain bool) string {
	use := "var _ = "
	if isType {
		use = "var _ *"
	}
	body := "package main\n\nimport \"" + path + "\"\n\n" + use + path[strings.LastIndex(path, "/")+1:] + "." + name + "\n"
	if withMain {
		body += "\nfunc main() {}\n"
	}
	return body
}

// TestEachSharedCallRowIsRedOutsideItsOwner: for each row of gate/shared.json
// that is banned and denies a call, a product file of a package that is
// neither the owner nor allowed, naming the call, is refused with the row's
// message, one plant for each call of the row. The owner's own file and each
// allowed package's file get no finding with the row's message, and a test
// file gets none where the row spares test files and is refused with it where
// the row does not. The control is the same module without the plant; a call
// another ban also names (syscall.Flock, under supply.intake.6) is reported
// there too, so each verdict reads the row's own message on the file's line,
// not the run's exit. The module is this one's go.mod and go.sum, read with
// no network, so a call of a shared module is named at the version go.mod
// pins; the run is for linux, where every call of the rows is declared.
// Risk: a call whose ban renders and stops nothing, a row whose render loses
// a call, or one that stops its owner.
func TestEachSharedCallRowIsRedOutsideItsOwner(t *testing.T) {
	t.Parallel()
	s, tb := sharedRegistry(t)
	var rows []layers.Capability
	for _, c := range s.Rows {
		if c.Banned() && slices.ContainsFunc(c.Primitives, func(p layers.Primitive) bool { return p.Call != "" }) {
			rows = append(rows, c)
		}
	}
	if len(rows) == 0 {
		t.Fatal("no banned row of gate/shared.json denies a call, so nothing is planted")
	}
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(goMod), "module "+tb.Module+"\n") {
		t.Fatalf("go.mod does not open with the module %s", tb.Module)
	}
	goSum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	bin := pinnedLint(t)
	forbidigo := func() *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), "golangci-lint", "run", "--enable-only=forbidigo",
			"--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./...")
		cmd.Env = []string{"GOFLAGS=-mod=mod", "GOPROXY=off", "GOOS=linux"}
		return cmd
	}
	// said is whether a line of out reports file with says.
	said := func(out, file, says string) bool {
		return slices.ContainsFunc(strings.Split(out, "\n"), func(l string) bool {
			return strings.HasPrefix(l, file+":") && strings.Contains(l, says)
		})
	}
	const outside = "cmd/gragas-docs"
	for _, c := range rows {
		for _, pr := range c.Primitives {
			if pr.Call == "" {
				continue
			}
			path := pr.Path()
			name := strings.TrimPrefix(pr.Call, path+".")
			isType := namesAType(t, path, name)
			t.Run(c.Name+" "+pr.Call, func(t *testing.T) {
				if c.Owner == outside || slices.ContainsFunc(c.Allow, func(a layers.Allowance) bool { return a.Package == outside }) {
					t.Fatalf("%s owns or is allowed %s, so it cannot stand outside", outside, c.Name)
				}
				files := map[string]string{
					".golangci.yml":      lintConfig(t),
					"go.mod":             string(goMod),
					"go.sum":             string(goSum),
					c.Owner + "/own.go":  callFile(path, name, isType, true),
					outside + "/main.go": "package main\n\nfunc main() {}\n",
				}
				for _, a := range c.Allow {
					files[a.Package+"/allowed.go"] = callFile(path, name, isType, true)
				}
				if c.Tests.Spares(pr.Call) {
					files[outside+"/spared_test.go"] = callFile(path, name, isType, false)
				}
				says := layers.SharedRule + ": " + c.Name + " belongs to " + c.Owner
				// A row whose owner makes none of the calls refuses the owner's file too, and only that one.
				own := c.Owner + "/own.go"
				out, _ := lint(t, bin, writeModule(t, files), forbidigo())
				if said(out, own, says) != c.NoOwnerCalls {
					t.Fatalf("the owner naming %s is refused = %v, want %v:\n%s", pr.Call, !c.NoOwnerCalls, c.NoOwnerCalls, out)
				}
				if slices.ContainsFunc(strings.Split(out, "\n"), func(l string) bool { return strings.Contains(l, says) && !strings.HasPrefix(l, own+":") }) {
					t.Fatalf("an allowed package or the spared test file naming %s is refused saying %q:\n%s", pr.Call, says, out)
				}
				files[outside+"/plant.go"] = callFile(path, name, isType, false)
				out, ok := lint(t, bin, writeModule(t, files), forbidigo())
				if ok || !said(out, outside+"/plant.go", says) || strings.Contains(out, "spared_test.go") {
					t.Errorf("a product file of %s naming %s gave ok=%v, want it refused saying %q and the test file spared:\n%s", outside, pr.Call, ok, says, out)
				}
				delete(files, outside+"/plant.go")
				files[outside+"/plant_test.go"] = callFile(path, name, isType, false)
				delete(files, outside+"/spared_test.go")
				out, ok = lint(t, bin, writeModule(t, files), forbidigo())
				if !c.Tests.Spares(pr.Call) && (ok || !said(out, outside+"/plant_test.go", says)) {
					t.Errorf("a test file of %s naming %s gave ok=%v, want it refused saying %q, as the row spares no test file this call:\n%s", outside, pr.Call, ok, says, out)
				}
				if c.Tests.Spares(pr.Call) && strings.Contains(out, says) {
					t.Errorf("a test file of %s naming %s is refused saying %q, though the row spares test files:\n%s", outside, pr.Call, says, out)
				}
			})
		}
	}
}

// TestTheArchiveAndFetchRowsSpareNoTestFile holds the two rows whose test files go through a helper
// (internal/repo/archivetest and internal/repo/nettest) to no reprieve: a test file builds an archive or
// serves over HTTP through the helper, so the import-row test's planted test file is refused for both.
// Risk: a reprieve put back on either row, so a test file imports archive/tar or net/http again.
func TestTheArchiveAndFetchRowsSpareNoTestFile(t *testing.T) {
	t.Parallel()
	s, _ := sharedRegistry(t)
	seen := 0
	for _, c := range s.Rows {
		if c.Name != "archive" && c.Name != "fetch" {
			continue
		}
		seen++
		if c.Tests != nil {
			t.Errorf("the %s row spares test files again; they go through its helper", c.Name)
		}
	}
	if seen != 2 {
		t.Fatalf("found %d of the archive and fetch rows, want 2", seen)
	}
}
