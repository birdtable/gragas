package internal

// The store (internal/host/store, G15) links DuckDB through cgo, so `task lint`
// runs the rest of the tree with cgo off and leaves it out (gate/cgo-free.sh).
// The lint-store member of the Taskfile runs the pinned golangci-lint with the
// repository's own .golangci.yml over the store's packages with cgo on, and
// `task lint` and ci-store both run that member. These tests hold the member's
// shape and run that very file over a temporary module with a store package of
// its own, with a plant and a control.

import (
	"os/exec"
	"strings"
	"testing"
)

// storeLintPlants is a module that holds a store package of its own, at the
// path layers.yaml names: the store imports the driver (a stand-in a replace
// directive points at, so the plants build with no network), builds one query
// by concatenation from its parameter (a hit of gosec's G202), and holds a
// control that passes the value as a query argument; the module holds one file
// that imports the driver elsewhere, and one in a folder named store below it,
// both of which stay refused.
func storeLintPlants(config string) map[string]string {
	const driver = "github.com/duckdb/duckdb-go/v2"
	return map[string]string{
		".golangci.yml": config,
		"go.mod":        "module example.com/planted\n\ngo 1.23.0\n\nrequire " + driver + " v2.0.0\n\nreplace " + driver + " => ./stub\n",
		"stub/go.mod":   "module " + driver + "\n\ngo 1.23.0\n",
		"stub/p.go":     "// Package duckdb is a stand-in.\npackage duckdb\n\n// Name is a stand-in.\nconst Name = \"x\"\n",
		"plantroot/x.go": "// Package plantroot imports the driver from another package of the module.\npackage plantroot\n\n" +
			"import \"" + driver + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return duckdb.Name }\n",
		"plantroot/store/y.go": "// Package store is a folder named like the store, deeper down in the module.\npackage store\n\n" +
			"import \"" + driver + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return duckdb.Name }\n",
		"internal/host/store/hit.go": "// Package store is the store.\npackage store\n\n" +
			"import (\n\t\"database/sql\"\n\n\t\"" + driver + "\"\n)\n\n" +
			"// Find builds its query by concatenation from its parameter.\n" +
			"func Find(db *sql.DB, name string) error {\n\tq := \"SELECT id FROM t WHERE name = '\" + name + \"'\"\n\t_, err := db.Query(q)\n\treturn err\n}\n\n" +
			"// Driver reads the stand-in, so the store imports the driver.\nfunc Driver() string { return duckdb.Name }\n",
		"internal/host/store/control.go": "package store\n\nimport \"database/sql\"\n\n" +
			"// Bound passes its parameter as a query argument.\n" +
			"func Bound(db *sql.DB, name string) error {\n\t_, err := db.Query(\"SELECT id FROM t WHERE name = ?\", name)\n\treturn err\n}\n",
	}
}

// TestTheStoreLintIsRedOnAStoreHit runs the pinned golangci-lint with the
// repository's own .golangci.yml, over the store's packages as lint-store does,
// over storeLintPlants: a query built by concatenation in the store is
// reported by gosec (G202), the store's own import of the driver is reported by
// no depguard row, and the control that binds its value is reported by none.
// The same file run over the whole module still refuses the file elsewhere that
// imports the driver, and the one in a folder named store below the module,
// with the row's reason.
// Planted failure: the member runs no lint over the store, or layers.yaml drops
// the owner of the driver row, so the store refuses its own driver import, or
// drops the row, so a file elsewhere imports the driver unrefused.
func TestTheStoreLintIsRedOnAStoreHit(t *testing.T) {
	bin := pinnedLint(t)
	dir := writeModule(t, storeLintPlants(lintConfig(t)))
	// the member's own command, over the store's packages
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run", "-c", ".golangci.yml",
		"--enable-only=gosec,depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./internal/host/store/..."))
	if ok {
		t.Fatalf("the store hit is not reported:\n%s", out)
	}
	var found bool
	for line := range strings.SplitSeq(out, "\n") {
		found = found || strings.HasPrefix(line, "internal/host/store/hit.go:") && strings.Contains(line, "G202") && strings.Contains(line, "(gosec)")
		if strings.Contains(line, "(depguard)") {
			t.Errorf("the store is refused its own import: %s", line)
		}
		if strings.HasPrefix(line, "internal/host/store/control.go:") {
			t.Errorf("a control is reported: %s", line)
		}
	}
	if !found {
		t.Errorf("the lint does not name hit.go by G202:\n%s", out)
	}
	wholeOut, wholeOK := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run", "-c", ".golangci.yml",
		"--enable-only=gosec,depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if wholeOK {
		t.Fatalf("the files that import the driver elsewhere are not reported:\n%s", wholeOut)
	}
	var refused, nested bool
	for line := range strings.SplitSeq(wholeOut, "\n") {
		nested = nested || strings.HasPrefix(line, "plantroot/store/y.go") && strings.Contains(line, "(depguard)")
		refused = refused || strings.HasPrefix(line, "plantroot/x.go") && strings.Contains(line, "internal/host/store alone links DuckDB") && strings.Contains(line, "(depguard)")
		if strings.HasPrefix(line, "internal/host/store/") && strings.Contains(line, "(depguard)") {
			t.Errorf("the whole run refuses the store its own import: %s", line)
		}
	}
	if !refused {
		t.Errorf("the file elsewhere is not refused by its row:\n%s", wholeOut)
	}
	if !nested {
		t.Errorf("a folder named store below the module is spared the ban, as the store's own folder is not:\n%s", wholeOut)
	}
}

// taskMember is the text of the Taskfile member name: from its head line to
// the blank line that ends it, or the end of the file.
func taskMember(t *testing.T, name string) string {
	t.Helper()
	text := read(t, "Taskfile.yml")
	at := strings.Index(text, "\n  "+name+":\n")
	if at < 0 {
		t.Fatalf("Taskfile.yml has no member %s", name)
	}
	rest := text[at+1:]
	if end := strings.Index(rest, "\n\n"); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// TestTheStoreLintMemberRunsTheRepositoryConfigOverTheStoreInLintAndCiStore
// holds the shape of the lint-store member and its places: it runs, with cgo
// on, the pinned golangci-lint over the store's packages, with the
// repository's own config (the one in the root, which the run reads by
// itself), and both `task lint` and the ci-store target run it. Each plant
// removes one part of the member and the check names it.
// Planted failure: the member drops its CGO_ENABLED=1, the pinned program, the
// store's packages, or its place in lint or in ci-store.
func TestTheStoreLintMemberRunsTheRepositoryConfigOverTheStoreInLintAndCiStore(t *testing.T) {
	t.Parallel()
	for _, part := range []struct{ in, want string }{
		{"lint-store", "CGO_ENABLED=1 {{.TOOLS}}/golangci-lint{{exeExt}} run"},
		{"lint-store", "--allow-parallel-runners ./internal/host/store/..."},
		{"lint", "- task: lint-store\n"},
		{"ci-store", "- task: lint-store\n"},
	} {
		member := taskMember(t, part.in)
		if !strings.Contains(member, part.want) {
			t.Errorf("%s lacks %q:\n%s", part.in, part.want, member)
		}
		plant := strings.Replace(member, part.want, "", 1)
		if plant == member || strings.Contains(plant, part.want) {
			t.Errorf("%s: the plant of %q changed nothing", part.in, part.want)
		}
	}
	if member := taskMember(t, "lint-store"); strings.Contains(member, "internal: true") || strings.Contains(member, "dir:") || strings.Contains(member, " -c ") {
		t.Errorf("lint-store is internal, runs from a folder of its own or names a config of its own:\n%s", member)
	}
}
