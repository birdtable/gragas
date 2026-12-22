package internal

import (
	"fmt"
	"os/exec"
	"path"
	"strings"
	"testing"
)

// TestAnAlsoRowOfATestHelperNamesItsFiles: a library that is a test helper by
// its name, such as trusttest, uitest or go-testkit, is named in files by
// every also row, since a row that names none lets a product file of the whole
// folder import it. It reads the loaded table, where a tests: only library's
// rows already name tests. An owner that is itself a test helper has no
// product file to hold.
func TestAnAlsoRowOfATestHelperNamesItsFiles(t *testing.T) {
	t.Parallel()
	helper := func(p string) bool {
		base := path.Base(p)
		return strings.HasSuffix(base, "test") || strings.HasSuffix(base, "testing") || strings.HasSuffix(base, "testkit")
	}
	held := 0
	for _, e := range table(t).External {
		if !helper(e.Path) {
			continue
		}
		for _, a := range e.Also {
			if helper(a.Owner) {
				continue
			}
			held++
			if len(a.Files) == 0 {
				t.Errorf("the also row of %s for %s names no files: name tests, or the files that import it", a.Owner, e.Path)
			}
		}
	}
	if held == 0 {
		t.Fatal("no also row of a test helper was read, so nothing is held")
	}
}

// TestAProductFileImportingATestHelperIsRedInEachTestOnlyFolder: in each of
// these folders, whose row for a test helper names its test files only, a
// product file that imports the helper is red, and a test file that does the
// same stays green. Planted: the lint config sparing the whole of
// internal/cli/root.
func TestAProductFileImportingATestHelperIsRedInEachTestOnlyFolder(t *testing.T) {
	t.Parallel()
	const files, console = "github.com/birdtable/go-files", "github.com/birdtable/go-console"
	const bits, frames = files + "/trust/trusttest", console + "/uitest"
	folders := []struct{ owner, name, lib string }{
		{"internal/host/git", "git", bits},
		{"internal/host/tool", "tool", bits},
		{"internal/host/trust", "trust", bits},
		{"cmd/gragas-tmp", "main", bits},
		{"internal/cli/root", "root", frames},
	}
	module := func(product bool) map[string]string {
		m := map[string]string{
			".golangci.yml": lintConfig(t),
			"go.mod": "module " + table(t).Module + "\n\ngo 1.23.0\n\nrequire (\n\t" +
				console + " v0.0.0\n\t" + files + " v0.0.0\n)\n",
			"vendor/modules.txt": "# " + console + " v0.0.0\n## explicit\n" + frames + "\n" +
				"# " + files + " v0.0.0\n## explicit\n" + bits + "\n",
			"vendor/" + bits + "/trusttest.go": "package trusttest\n\n// One is a value.\nvar One = 1\n",
			"vendor/" + frames + "/uitest.go":  "package uitest\n\n// One is a value.\nvar One = 1\n",
		}
		for _, f := range folders {
			use := fmt.Sprintf("import %q\n\nvar _ = %s.One\n", f.lib, path.Base(f.lib))
			body := "package " + f.name + "\n\n"
			if f.name == "main" {
				m[f.owner+"/main.go"] = body + "func main() {}\n"
			} else {
				m[f.owner+"/doc.go"] = body
			}
			m[f.owner+"/helper_test.go"] = body + use
			if product {
				m[f.owner+"/product.go"] = body + use
			}
		}
		return m
	}
	bin := pinnedLint(t)
	depguard := func() *exec.Cmd {
		return exec.CommandContext(t.Context(), "golangci-lint", "run", "--allow-parallel-runners", "--default=none", "--enable=depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "./...")
	}
	if out, ok := lint(t, bin, writeModule(t, module(false)), depguard()); !ok {
		t.Fatalf("a test file importing its test helper is refused:\n%s", out)
	}
	out, ok := lint(t, bin, writeModule(t, module(true)), depguard())
	if ok || strings.Contains(out, "helper_test.go") {
		t.Errorf("the planted product files gave ok=%v, want them refused and the test files spared:\n%s", ok, out)
	}
	for _, f := range folders {
		if !strings.Contains(out, f.owner+"/product.go") {
			t.Errorf("a product file of %s importing %s is not refused:\n%s", f.owner, f.lib, out)
		}
	}
}
