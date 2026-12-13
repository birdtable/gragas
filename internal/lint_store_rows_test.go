package internal

// The two depguard rows of layers.yaml that give the store its owners
// (G15): the DuckDB driver is imported by the package internal/host/store
// alone, and that package by its measuring main alone, since the store is a
// package of this module, linked through cgo, and no command of gragas reads
// it yet. The rows are the two external rows with an owner, rendered into
// .golangci.yml.

import (
	"os/exec"
	"strings"
	"testing"
)

// storeRowPlants is a module of the plants of the two rows: an import of the
// driver, of one of its sub-packages and of the store, each in a package where
// it is refused, a package that imports none, and the two owners, the store
// that imports the driver and the measuring main that imports the store, where
// each import is held. The imported modules are stand-ins that replace
// directives point at, so the plants build with no network.
func storeRowPlants(config string) map[string]string {
	const store = "github.com/birdtable/gragas/internal/host/store"
	stubs := map[string]string{
		"github.com/duckdb/duckdb-go/v2":     "duckdb",
		"github.com/duckdb/duckdb-go/v2/sub": "sub",
		store:                                "store",
		store + "/x":                         "x",
	}
	files := map[string]string{".golangci.yml": config}
	var requires, replaces strings.Builder
	for _, path := range []string{"github.com/duckdb/duckdb-go/v2", store} {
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
	files["plantstore/x.go"] = use("plantstore", store, "store")
	files["plantstorex/x.go"] = use("plantstorex", store+"/x", "x")
	files["internal/host/store/x.go"] = use("store", "github.com/duckdb/duckdb-go/v2", "duckdb")
	files["internal/host/store/cmd/measure/x.go"] = use("measure", store, "store")
	files["plain/x.go"] = "// Package plain is a control: it names neither the driver nor the store.\npackage plain\n\n// Is names none.\nfunc Is() string { return \"none\" }\n"
	return files
}

// TestTheLintShowsADuckdbOrStoreImportRed runs the pinned golangci-lint with
// the repository's own .golangci.yml over the plants of storeRowPlants: an
// import of the driver, of a package under it, of the store and of a package
// under the store is each reported by depguard with its row's reason, and a
// package that imports none is reported by neither, nor is the store that
// imports the driver or its measuring main that imports the store.
// Planted failure: layers.yaml drops the duckdb or the store row, or gives one
// another owner, so the owner is refused or a plant is not.
func TestTheLintShowsADuckdbOrStoreImportRed(t *testing.T) {
	bin := pinnedLint(t)
	dir := writeModule(t, storeRowPlants(lintConfig(t)))
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("the plants are not reported:\n%s", out)
	}
	for _, want := range []struct{ file, reason string }{
		{"plantduck/x.go", "internal/host/store alone links DuckDB through cgo"},
		{"plantsub/x.go", "internal/host/store alone links DuckDB through cgo"},
		{"plantstore/x.go", "the one file that imports it is its measuring main"},
		{"plantstorex/x.go", "the one file that imports it is its measuring main"},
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
		for _, spared := range []string{"plain/", "internal/host/store/"} {
			if strings.HasPrefix(line, spared) {
				t.Errorf("a control or an owner is reported: %s", line)
			}
		}
	}
}
