package internal

// The parallel-test linters of the shared preset (go.cycle.2, tests.runners.4):
// the preset shows a serial test red and one that says why green. The packages
// of this repository that are still serial are held in tree_parallel_test.go.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// parallelPlants is a module of the plants of paralleltest and tparallel, one
// package each: the serial test and the half-parallel one are red, and the
// parallel test and the serial one with its reason are green.
func parallelPlants(preset string) map[string]string {
	pkg := func(name, body string) string {
		return "// Package " + name + " is a plant of the parallel-test linters.\npackage " + name + "\n\nimport \"testing\"\n\n" + body
	}
	return map[string]string{
		".golangci.yml":       preset,
		"go.mod":              "module example.com/planted\n\ngo 1.23.0\n",
		"serial/x_test.go":    pkg("serial", "func TestAlone(t *testing.T) { t.Log(\"alone\") }\n"),
		"halfway/x_test.go":   pkg("halfway", "func TestParent(t *testing.T) {\n\tt.Parallel()\n\tt.Run(\"child\", func(t *testing.T) { t.Log(\"child\") })\n}\n"),
		"parallel/x_test.go":  pkg("parallel", "func TestTogether(t *testing.T) {\n\tt.Parallel()\n\tt.Run(\"child\", func(t *testing.T) {\n\t\tt.Parallel()\n\t\tt.Log(\"child\")\n\t})\n}\n"),
		"reasoned/x_test.go":  pkg("reasoned", "//nolint:paralleltest // serial: it sets an environment variable\nfunc TestAlone(t *testing.T) { t.Log(\"alone\") }\n"),
		"reasoned2/x_test.go": pkg("reasoned2", "func TestOne(t *testing.T) {\n\tt.Parallel()\n\tt.Log(\"one\")\n}\n"),
	}
}

// TestThePresetShowsASerialTestRedAndOneWithItsReasonGreen runs the pinned
// golangci-lint with presets/golangci-lint/golangci.yml over a module of plants:
// a test with no t.Parallel is reported by paralleltest, a parent that is
// parallel over a subtest that is not by tparallel, and the parallel test, the
// one whose suppression of paralleltest gives a serial: reason and the second parallel test
// are reported by nothing, nolintlint included.
// Planted failure: the preset drops paralleltest or tparallel, or lets a
// serial test pass.
func TestThePresetShowsASerialTestRedAndOneWithItsReasonGreen(t *testing.T) {
	t.Parallel()
	preset, err := os.ReadFile(filepath.Join(root, "presets", "golangci-lint", "golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	bin := pinnedLint(t)
	dir := writeModule(t, parallelPlants(string(preset)))
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=paralleltest,tparallel,nolintlint", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("the plants are not reported:\n%s", out)
	}
	for _, want := range []string{"serial/x_test.go", "(paralleltest)", "halfway/x_test.go", "(tparallel)"} {
		if !strings.Contains(out, want) {
			t.Errorf("the lint does not say %q:\n%s", want, out)
		}
	}
	for _, spared := range []string{"parallel/x_test.go", "reasoned/x_test.go", "reasoned2/x_test.go"} {
		for line := range strings.SplitSeq(out, "\n") {
			if strings.HasPrefix(line, spared) {
				t.Errorf("a control is reported: %s", line)
			}
		}
	}
}

// parallelLinters are the two linters the preset turns on for go.cycle.2 and
// tests.runners.4.
func parallelLinters() []string { return []string{"paralleltest", "tparallel"} }

// absentLinters are the wanted linters that enable does not hold.
func absentLinters(enable, want []string) []string {
	return slices.DeleteFunc(slices.Clone(want), func(l string) bool { return slices.Contains(enable, l) })
}

// TestThePresetEnablesBothParallelLinters reads linters.enable of
// presets/golangci-lint/golangci.yml, since the runner test's --enable-only turns the
// linters on whatever the preset says.
// Planted failure: either linter commented out of the preset's enable list.
func TestThePresetEnablesBothParallelLinters(t *testing.T) {
	t.Parallel()
	enable := ordered.Strings(listAt(lintDoc(t, "presets/golangci-lint/golangci.yml"), "linters.enable"))
	for _, l := range absentLinters(enable, parallelLinters()) {
		t.Errorf("presets/golangci-lint/golangci.yml does not enable %s", l)
	}
	if got := absentLinters([]string{"paralleltest"}, parallelLinters()); !slices.Equal(got, []string{"tparallel"}) {
		t.Errorf("a preset that drops tparallel is not seen: %v", got)
	}
}

// serialLintOutput is the findings of paralleltest and tparallel alone, the
// exclusion dropped (conf), over the packages pkgs of the module at abs, each
// alone and not its sub-packages, for the host. The lint of
// another system's files (scripts/os-packages) went with the
// tier runner: a serial test in a file built for another system is
// judged by the runner on that system. It stands in this file, beside the
// other run of the linter, so that suppressions.txt's exec-args rows do not move.
func serialLintOutput(t *testing.T, bin, abs, module, conf string, pkgs []string) string {
	t.Helper()
	if len(pkgs) == 0 {
		t.Fatal("no listed package to lint")
	}
	cmd := exec.CommandContext(t.Context(), "golangci-lint", "run", "--enable-only=paralleltest,tparallel", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "--path-mode=abs")
	cmd.Args = append(cmd.Args, "--config", conf)
	for _, p := range pkgs {
		cmd.Args = append(cmd.Args, "./"+p)
	}
	out, _ := lint(t, bin, abs, cmd)
	return out
}
