package internal

// The two depguard rows of gragas's own for the register's libraries:
// no-atomic-write-module refuses the atomic-write alternatives, whose register
// row is still a spike so the preset holds none, and no-landlock refuses
// go-landlock, which go-proc's sandbox owns. The rows are in lint/project.yml's
// layer-rows text, rendered into .golangci.yml.

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// libraryRowPlant is one denied import: the path a plant imports, the module
// that holds it, and the row that refuses it with its library.
type libraryRowPlant struct {
	Import, Module, Rule, Instead string
}

// libraryRowPlants is each path the two rows deny. go-landlock is planted at
// its package, below the module the row names, as a real import would be.
func libraryRowPlants() []libraryRowPlant {
	return []libraryRowPlant{
		{"github.com/google/renameio", "github.com/google/renameio", "no-atomic-write-module", "github.com/birdtable/go-files/write"},
		{"github.com/moby/sys/atomicwriter", "github.com/moby/sys/atomicwriter", "no-atomic-write-module", "github.com/birdtable/go-files/write"},
		{"github.com/natefinch/atomic", "github.com/natefinch/atomic", "no-atomic-write-module", "github.com/birdtable/go-files/write"},
		{"github.com/dchest/safefile", "github.com/dchest/safefile", "no-atomic-write-module", "github.com/birdtable/go-files/write"},
		{"tailscale.com/atomicfile", "tailscale.com/atomicfile", "no-atomic-write-module", "github.com/birdtable/go-files/write"},
		{"github.com/landlock-lsm/go-landlock/landlock", "github.com/landlock-lsm/go-landlock", "no-landlock", "github.com/birdtable/go-proc/sandbox"},
	}
}

// libraryRowModule is a module of the plants under the given config: one
// package for each denied import, and a control that imports nothing. The
// imported modules are stand-ins that replace directives point at, so the
// plants build with no network.
func libraryRowModule(config string) map[string]string {
	files := map[string]string{".golangci.yml": config}
	var requires, replaces strings.Builder
	for i, p := range libraryRowPlants() {
		n := strconv.Itoa(i)
		stub := "stub/s" + n
		files[stub+"/go.mod"] = "module " + p.Module + "\n\ngo 1.23.0\n"
		pkgDir := stub + strings.TrimPrefix(p.Import, p.Module)
		files[pkgDir+"/s.go"] = "// Package stub is a stand-in.\npackage stub\n"
		files["d"+n+"/x.go"] = "// Package d" + n + " is a plant of a denied import.\npackage d" + n + "\n\nimport _ \"" + p.Import + "\"\n"
		requires.WriteString("\t" + p.Module + " v0.0.0\n")
		replaces.WriteString("\t" + p.Module + " => ./" + stub + "\n")
	}
	files["go.mod"] = "module example.com/planted\n\ngo 1.23.0\n\nrequire (\n" + requires.String() + ")\n\nreplace (\n" + replaces.String() + ")\n"
	files["plain/x.go"] = "// Package plain is the control: it imports nothing.\npackage plain\n\n// Is is a plain value.\nconst Is = 1\n"
	return files
}

// TestEachAtomicWriteAndLandlockImportIsRefusedWithItsLibrary runs the pinned
// golangci-lint with the repository's own .golangci.yml over the plants of
// libraryRowModule: each denied import is reported on its line by its row, with
// the library to use instead, and the control is not reported.
// Planted failure: lint/project.yml drops one deny entry of either row, or the
// row's desc stops naming its library.
func TestEachAtomicWriteAndLandlockImportIsRefusedWithItsLibrary(t *testing.T) {
	t.Parallel()
	bin := pinnedLint(t)
	cmd := exec.CommandContext(t.Context(), "golangci-lint", "run", "--enable-only=depguard",
		"--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./...")
	cmd.Env = []string{"GOFLAGS=-mod=mod", "GOPROXY=off"}
	out, ok := lint(t, bin, writeModule(t, libraryRowModule(lintConfig(t))), cmd)
	if ok {
		t.Fatalf("the plants are not reported:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	for i, p := range libraryRowPlants() {
		prefix := "d" + strconv.Itoa(i) + "/x.go:4:"
		var found bool
		for _, l := range lines {
			found = found || strings.HasPrefix(l, prefix) && strings.Contains(l, "'"+p.Rule+"'") &&
				strings.Contains(l, "supply.intake.1: ") && strings.Contains(l, "instead: "+p.Instead) && strings.Contains(l, "(depguard)")
		}
		if !found {
			t.Errorf("the import of %s is not reported by %s with its library %s", p.Import, p.Rule, p.Instead)
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "plain/") {
			t.Errorf("the control is reported: %s", l)
		}
	}
	if t.Failed() {
		t.Logf("the lint said:\n%s", out)
	}
}
