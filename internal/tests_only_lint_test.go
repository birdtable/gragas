package internal

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// TestATestsOnlyLibraryIsRefusedInAProductFile: the row of go-files/trust/trusttest is
// tests only, so a product file of its owner or of an also that names no files, and importing it,
// is red with the table's reason, and a test file of the same folder that does the same stays
// green. The control is the module with the test file alone, so the lint is running and reading
// the row.
func TestATestsOnlyLibraryIsRefusedInAProductFile(t *testing.T) {
	t.Parallel()
	tb := table(t)
	const lib = "github.com/birdtable/go-files"
	e, ok := tb.Owner(lib + "/trust/trusttest")
	if !ok || !e.TestsOnly {
		t.Fatalf("the row for %s/trust/trusttest is not tests only: %+v", lib, e)
	}
	use := fmt.Sprintf("import \"%s/trust/trusttest\"\n\nvar _ = trusttest.One\n", lib)
	for _, pkg := range []string{e.Owner, "internal/host/git"} {
		t.Run(pkg, func(t *testing.T) {
			t.Parallel()
			files := func(product bool) map[string]string {
				m := map[string]string{
					".golangci.yml":      lintConfig(t),
					"go.mod":             "module " + tb.Module + "\n\ngo 1.23.0\n\nrequire " + lib + " v0.0.0\n",
					"vendor/modules.txt": "# " + lib + " v0.0.0\n## explicit\n" + lib + "/trust/trusttest\n",
					"vendor/" + lib + "/trust/trusttest/trusttest.go": "package trusttest\n\n// One is a value.\nvar One = 1\n",
					pkg + "/pkg.go":            "package x\n",
					pkg + "/trusttest_test.go": "package x\n\n" + use,
				}
				if product {
					m[pkg+"/product.go"] = "package x\n\n" + use
				}
				return m
			}
			bin := pinnedLint(t)
			depguard := func() *exec.Cmd {
				return exec.CommandContext(t.Context(), "golangci-lint", "run", "--allow-parallel-runners", "--enable-only=depguard", "./...")
			}
			if out, ok := lint(t, bin, writeModule(t, files(false)), depguard()); !ok {
				t.Fatalf("a test file of %s importing trusttest is refused:\n%s", pkg, out)
			}
			out, ok := lint(t, bin, writeModule(t, files(true)), depguard())
			if ok || !strings.Contains(out, pkg+"/product.go") || !strings.Contains(out, lib+"/trust/trusttest") || strings.Contains(out, "trusttest_test.go") {
				t.Errorf("a product file of %s importing trusttest gave ok=%v, want it refused and the test file spared:\n%s", pkg, ok, out)
			}
		})
	}
}
