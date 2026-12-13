package internal

// The two depguard rows of layers.yaml that keep the store out of this module
// (G15): no file imports the DuckDB driver or the store, since the store is a
// module of its own, linked through cgo, and this module builds with
// CGO_ENABLED=0. The rows are the two external rows with no owner, rendered
// into .golangci.yml.

import (
	"os/exec"
	"strings"
	"testing"
)

// storeRowPlants is a module of the plants of the two rows: an import of the
// driver, of one of its sub-packages and of the store, each in a package where
// it is refused, and a package that imports none. The imported modules are
// stand-ins that replace directives point at, so the plants build with no
// network.
func storeRowPlants(config string) map[string]string {
	stubs := map[string]string{
		"github.com/duckdb/duckdb-go/v2":      "duckdb",
		"github.com/duckdb/duckdb-go/v2/sub":  "sub",
		"github.com/birdtable/gragas/store":   "store",
		"github.com/birdtable/gragas/store/x": "x",
	}
	files := map[string]string{".golangci.yml": config}
	var requires, replaces strings.Builder
	for _, path := range []string{"github.com/duckdb/duckdb-go/v2", "github.com/birdtable/gragas/store"} {
		dir := "stub/" + strings.ReplaceAll(path, "/", "_")
		files[dir+"/go.mod"] = "module " + path + "\n\ngo 1.23.0\n"
		version := "v0.0.0"
		if strings.HasSuffix(path, "/v2") {
			version = "v2.0.0"
		}
		requires.WriteString("\t" + path + " " + version + "\n")
		replaces.WriteString("\t" + path + " => ./" + dir + "\n")
		for imp, pkg := range stubs {
			if rest, ok := strings.CutPrefix(imp, path); ok {
				files[dir+rest+"/p.go"] = "// Package " + pkg + " is a stand-in.\npackage " + pkg + "\n\n// Name is a stand-in.\nconst Name = \"x\"\n"
			}
		}
	}
	files["go.mod"] = "module example.com/planted\n\ngo 1.23.0\n\nrequire (\n" + requires.String() + ")\n\nreplace (\n" + replaces.String() + ")\n"
	use := func(pkg, imp, name string) string {
		return "// Package " + pkg + " is a plant.\npackage " + pkg + "\n\nimport \"" + imp + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return " + name + ".Name }\n"
	}
	files["plantduck/x.go"] = use("plantduck", "github.com/duckdb/duckdb-go/v2", "duckdb")
	files["plantsub/x.go"] = use("plantsub", "github.com/duckdb/duckdb-go/v2/sub", "sub")
	files["plantstore/x.go"] = use("plantstore", "github.com/birdtable/gragas/store", "store")
	files["plantstorex/x.go"] = use("plantstorex", "github.com/birdtable/gragas/store/x", "x")
	files["plain/x.go"] = "// Package plain is a control: it names neither the driver nor the store.\npackage plain\n\n// Is names none.\nfunc Is() string { return \"none\" }\n"
	return files
}

// TestTheLintShowsADuckdbOrStoreImportRed runs the pinned golangci-lint with
// the repository's own .golangci.yml over the plants of storeRowPlants: an
// import of the driver, of a package under it, of the store and of a package
// under the store is each reported by depguard with its row's reason, and a
// package that imports none is reported by neither.
// Planted failure: layers.yaml drops the duckdb or the store row, or gives one
// an owner, so no row is rendered to refuse it.
func TestTheLintShowsADuckdbOrStoreImportRed(t *testing.T) {
	bin := pinnedLint(t)
	dir := writeModule(t, storeRowPlants(lintConfig(t)))
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("the plants are not reported:\n%s", out)
	}
	for _, want := range []struct{ file, reason string }{
		{"plantduck/x.go", "the store module (store/) alone links DuckDB"},
		{"plantsub/x.go", "the store module (store/) alone links DuckDB"},
		{"plantstore/x.go", "the store is a module of its own"},
		{"plantstorex/x.go", "the store is a module of its own"},
	} {
		var found bool
		for line := range strings.SplitSeq(out, "\n") {
			found = found || strings.HasPrefix(line, want.file) && strings.Contains(line, want.reason) && strings.Contains(line, "(depguard)")
		}
		if !found {
			t.Errorf("the lint does not name %s by its row:\n%s", want.file, out)
		}
	}
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "plain/") {
			t.Errorf("a control is reported: %s", line)
		}
	}
}
