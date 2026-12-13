package internal

// The store module (store/, G15) is a module of its own, so `task lint`, which
// runs ./... from the root, never reaches it. The lint-store member of the
// Taskfile runs the pinned golangci-lint with the repository's own
// .golangci.yml from store/, and ci-store runs that member. These tests hold
// the member's shape and run that very file over a temporary module with a
// store/ folder of its own, with a plant and a control.

import (
	"os/exec"
	"strings"
	"testing"
)

// storeLintPlants is a root module that holds a store/ module of its own: the
// store module imports the driver (a stand-in a replace directive points at,
// so the plants build with no network), builds one query by concatenation from
// its parameter (a hit of gosec's G202), and holds a control that passes the
// value as a query argument; the root holds one file that imports the driver,
// which stays refused.
func storeLintPlants(config string) map[string]string {
	const driver = "github.com/duckdb/duckdb-go/v2"
	return map[string]string{
		".golangci.yml": config,
		"go.mod":        "module example.com/planted\n\ngo 1.23.0\n\nrequire " + driver + " v2.0.0\n\nreplace " + driver + " => ./stub\n",
		"stub/go.mod":   "module " + driver + "\n\ngo 1.23.0\n",
		"stub/p.go":     "// Package duckdb is a stand-in.\npackage duckdb\n\n// Name is a stand-in.\nconst Name = \"x\"\n",
		"plantroot/x.go": "// Package plantroot imports the driver from the root module.\npackage plantroot\n\n" +
			"import \"" + driver + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return duckdb.Name }\n",
		"plantroot/store/y.go": "// Package store is a folder named like the module, deeper down in the root module.\npackage store\n\n" +
			"import \"" + driver + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return duckdb.Name }\n",
		"store/go.mod": "module example.com/planted/store\n\ngo 1.23.0\n\nrequire " + driver + " v2.0.0\n\nreplace " + driver + " => ../stub\n",
		"store/hit.go": "// Package store is the module of its own.\npackage store\n\n" +
			"import (\n\t\"database/sql\"\n\n\t\"" + driver + "\"\n)\n\n" +
			"// Find builds its query by concatenation from its parameter.\n" +
			"func Find(db *sql.DB, name string) error {\n\tq := \"SELECT id FROM t WHERE name = '\" + name + \"'\"\n\t_, err := db.Query(q)\n\treturn err\n}\n\n" +
			"// Driver reads the stand-in, so the store module imports the driver.\nfunc Driver() string { return duckdb.Name }\n",
		"store/control.go": "package store\n\nimport \"database/sql\"\n\n" +
			"// Bound passes its parameter as a query argument.\n" +
			"func Bound(db *sql.DB, name string) error {\n\t_, err := db.Query(\"SELECT id FROM t WHERE name = ?\", name)\n\treturn err\n}\n",
	}
}

// TestTheStoreLintIsRedOnAStoreHit runs the pinned golangci-lint with the
// repository's own .golangci.yml, from store/ as lint-store does, over
// storeLintPlants: a query built by concatenation in the store module is
// reported by gosec (G202), the store module's own import of the driver is
// reported by no depguard row, and the control that binds its value is reported
// by none. The same file run from the root still refuses the root file that
// imports the driver, with its row's reason.
// Planted failure: the member runs no lint over store/, or layers.yaml drops
// the modules key of a store row, so the module refuses its own driver import,
// or drops the row, so a root file imports the driver unrefused.
func TestTheStoreLintIsRedOnAStoreHit(t *testing.T) {
	bin := pinnedLint(t)
	dir := writeModule(t, storeLintPlants(lintConfig(t)))
	// the member's own command, from store/ with the config one folder up
	out, ok := lint(t, bin, dir+"/store", exec.CommandContext(t.Context(), "golangci-lint", "run", "-c", "../.golangci.yml",
		"--enable-only=gosec,depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("the store hit is not reported:\n%s", out)
	}
	var found bool
	for line := range strings.SplitSeq(out, "\n") {
		found = found || strings.HasPrefix(line, "store/hit.go:") && strings.Contains(line, "G202") && strings.Contains(line, "(gosec)")
		if strings.Contains(line, "(depguard)") {
			t.Errorf("the store module is refused its own import: %s", line)
		}
		if strings.HasPrefix(line, "store/control.go:") {
			t.Errorf("a control is reported: %s", line)
		}
	}
	if !found {
		t.Errorf("the lint does not name hit.go by G202:\n%s", out)
	}
	rootOut, rootOK := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run", "-c", ".golangci.yml",
		"--enable-only=gosec,depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if rootOK {
		t.Fatalf("the root file that imports the driver is not reported:\n%s", rootOut)
	}
	var refused, nested bool
	for line := range strings.SplitSeq(rootOut, "\n") {
		nested = nested || strings.HasPrefix(line, "plantroot/store/y.go") && strings.Contains(line, "(depguard)")
		refused = refused || strings.HasPrefix(line, "plantroot/x.go") && strings.Contains(line, "the store module (store/) alone links DuckDB") && strings.Contains(line, "(depguard)")
		if strings.HasPrefix(line, "store/") {
			t.Errorf("the root run reads the store module: %s", line)
		}
	}
	if !refused {
		t.Errorf("the root file is not refused by its row:\n%s", rootOut)
	}
	if !nested {
		t.Errorf("a folder named store below the root is spared the ban, as the module's own folder is:\n%s", rootOut)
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

// TestTheStoreLintMemberRunsTheRepositoryConfigFromStoreInCiStore holds the
// shape of the lint-store member and its place in ci-store: it runs from
// store/, with cgo on, the pinned golangci-lint with the repository's own
// config, and the ci-store target runs it. Each plant removes one part of the
// member and the check names it.
// Planted failure: the member drops dir: store, its CGO_ENABLED=1, the
// pinned program, the repository's config or its place in ci-store.
func TestTheStoreLintMemberRunsTheRepositoryConfigFromStoreInCiStore(t *testing.T) {
	t.Parallel()
	for _, part := range []struct{ in, want string }{
		{"lint-store", "    dir: store\n"},
		{"lint-store", "CGO_ENABLED=1 {{.TOOLS}}/golangci-lint{{exeExt}} run"},
		{"lint-store", "-c ../.golangci.yml"},
		{"lint-store", "--allow-parallel-runners ./..."},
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
	if member := taskMember(t, "lint-store"); strings.Contains(member, "internal: true") {
		t.Errorf("lint-store is internal, so no builder can run it by name:\n%s", member)
	}
}
