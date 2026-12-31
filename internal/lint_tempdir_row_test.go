package internal

// The ban of gragas's own on testing's TempDir: a test's folder is testkit's
// TempDir, which fails a test that leaves a file open under it. The row is in
// lint/project.yml, rendered into .golangci.yml.

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestTheLintShowsTestingsTempDirRedEverywhere runs the pinned golangci-lint
// with the repository's .golangci.yml over a plant of TempDir on each of
// testing's types, in a test file and in one that is none: every plant is
// reported with the ban's message, so no file is spared.
// Planted failure: lint/project.yml drops the row, narrows it past one of the
// types, or an exclusion spares the test files or the others.
func TestTheLintShowsTestingsTempDirRedEverywhere(t *testing.T) {
	t.Parallel()
	const says = "tests.isolation: a test's folder is testenv.TempDir(t)"
	files, _ := osBanModule(t, nil)
	var plants []string
	for i, typ := range []string{"*testing.T", "*testing.B", "*testing.F", "testing.TB"} {
		for _, name := range []string{fmt.Sprintf("plants/p%d.go", i), fmt.Sprintf("plants/p%d_test.go", i)} {
			fn := fmt.Sprintf("p%d", i)
			if strings.HasSuffix(name, "_test.go") {
				fn += "InATest"
			}
			files[name] = "package plants\n\nimport \"testing\"\n\nfunc " + fn + "(t " + typ + ") string {\n\treturn t.TempDir()\n}\n\nvar _ = " + fn + "\n"
			plants = append(plants, name+":6:")
		}
	}
	bin := pinnedLint(t)
	out, ok := lint(t, bin, writeModule(t, files), exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=forbidigo", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("no plant is reported:\n%s", out)
	}
	report := strings.Split(out, "\n")
	for _, at := range plants {
		if !slices.ContainsFunc(report, func(l string) bool { return strings.HasPrefix(l, at) && strings.Contains(l, says) }) {
			t.Errorf("the plant at %s is not reported:\n%s", at, out)
		}
	}
}
