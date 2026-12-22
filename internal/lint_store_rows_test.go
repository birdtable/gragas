package internal

// The depguard row of layers.yaml that gives the store its driver: the
// DuckDB driver is imported by the package internal/host/store alone, since
// the store is a package of this module, linked through cgo. The row is the
// external row with an owner, rendered into .golangci.yml.

import (
	"os/exec"
	"strings"
	"testing"
)

// storeRowPlants is a module of the plants of the row: an import of the driver
// and of one of its sub-packages, each in a package where it is refused, a
// package that imports neither, and the owner, the store, where the import is
// held. The imported module is a stand-in that a replace directive points at,
// so the plants build with no network.
func storeRowPlants(config string) map[string]string {
	const driver = "github.com/duckdb/duckdb-go/v2"
	files := map[string]string{".golangci.yml": config}
	files["stub/go.mod"] = "module " + driver + "\n\ngo 1.23.0\n"
	standin := func(pkg string) string {
		return "// Package " + pkg + " is a stand-in.\npackage " + pkg + "\n\n// Name is a stand-in.\nconst Name = \"x\"\n"
	}
	files["stub/p.go"] = standin("duckdb")
	files["stub/sub/p.go"] = standin("sub")
	files["go.mod"] = "module example.com/planted\n\ngo 1.23.0\n\nrequire " + driver + " v2.0.0\n\nreplace " + driver + " => ./stub\n"
	use := func(pkg, imp, name string) string {
		return "// Package " + pkg + " is a plant.\npackage " + pkg + "\n\nimport \"" + imp + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return " + name + ".Name }\n"
	}
	files["plantduck/x.go"] = use("plantduck", driver, "duckdb")
	files["plantsub/x.go"] = use("plantsub", driver+"/sub", "sub")
	files["internal/host/store/x.go"] = use("store", driver, "duckdb")
	files["plain/x.go"] = "// Package plain is a control: it names not the driver.\npackage plain\n\n// Is names none.\nfunc Is() string { return \"none\" }\n"
	return files
}

// TestTheLintShowsADuckdbImportRed runs the pinned golangci-lint with the
// repository's own .golangci.yml over the plants of storeRowPlants: an import
// of the driver and of a package under it is each reported by depguard with
// the row's reason, and a package that imports neither is reported by
// neither, nor is the store that imports the driver.
// Planted failure: layers.yaml drops the duckdb row, or gives it another
// owner, so the owner is refused or a plant is not.
func TestTheLintShowsADuckdbImportRed(t *testing.T) {
	t.Parallel()
	bin := pinnedLint(t)
	dir := writeModule(t, storeRowPlants(lintConfig(t)))
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("the plants are not reported:\n%s", out)
	}
	for _, file := range []string{"plantduck/x.go", "plantsub/x.go"} {
		var found bool
		for line := range strings.SplitSeq(out, "\n") {
			found = found || strings.HasPrefix(line, file) && strings.Contains(line, "internal/host/store alone links DuckDB through cgo") && strings.Contains(line, "(depguard)")
		}
		if !found {
			t.Errorf("the lint does not name %s by its row:\n%s", file, out)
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
