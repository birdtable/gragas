package internal

// The plants of the explorer's two commit members: task
// explorer-format is red on a planted file Prettier would change and green on
// a formatted one, and task boards is red on a planted edit of one canvas page
// or of the seed and green on a clean copy. Each runs the pinned node of
// .tools/bin, which task tools puts there, so a run without the tools says
// so and fails.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestTheFormatMemberIsRedOnAPlantedFileAndGreenOnAFormattedOne: the commit's
// explorer-format lists an unformatted file and leaves it as it was
// (ts.cycle.1, the format half).
func TestTheFormatMemberIsRedOnAPlantedFileAndGreenOnAFormattedOne(t *testing.T) {
	dir := testenv.TempDir(t)
	file := filepath.Join(dir, "x.ts")
	if err := os.WriteFile(file, []byte("const a   =  1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, ok := runTask(t, "explorer-format", "FORMAT_DIRS="+filepath.ToSlash(dir)); ok || !strings.Contains(out, "x.ts") {
		t.Errorf("a misformatted file: ok %v, output %q, want a failure naming x.ts", ok, out)
	}
	if err := os.WriteFile(file, []byte("const a = 1;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, ok := runTask(t, "explorer-format", "FORMAT_DIRS="+filepath.ToSlash(dir)); !ok {
		t.Errorf("a formatted file: ok %v, output %q, want a pass", ok, out)
	}
	if err := os.WriteFile(file, []byte("const a   =  1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if before, _ := os.ReadFile(file); string(before) != "const a   =  1\n" {
		t.Fatal("the plant was not kept")
	}
	runTask(t, "explorer-format", "FORMAT_DIRS="+filepath.ToSlash(dir))
	if after, _ := os.ReadFile(file); string(after) != "const a   =  1\n" {
		t.Errorf("the check rewrote the file: %q", after)
	}
}

// formatRoot is a copied root explorer-format runs in: the repository's
// Taskfile, .gitignore and pinned Prettier, ignore as its .prettierignore, and
// one unformatted file in each place the check must not read:
// explorer's build output, and a generated .js and .d.ts outside it. authored
// is the authored file's text, at explorer/packages/contract/src/z.ts. It
// answers the copy's Taskfile. Prettier reads the ignore files of the folder it
// runs in alone, so a plant outside a root holding them would test nothing.
func formatRoot(t *testing.T, ignore, authored string) string {
	t.Helper()
	dir := testenv.TempDir(t)
	for _, name := range []string{"Taskfile.yml", ".gitignore", "internal/journeys/goldens.txt"} {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, dir, name, b)
	}
	copyTree(t, "tools/.node/node_modules/prettier", dir)
	put(t, dir, ".prettierignore", []byte(ignore))
	const js, dts = "const a   =  1\n", "export declare const a :number\n"
	for rel, body := range map[string]string{
		"explorer/packages/contract/dist/x.gen.js":   js,
		"explorer/packages/contract/dist/x.gen.d.ts": dts,
		"explorer/packages/contract/dist/plain.js":   js,
		"explorer/packages/contract/src/y.gen.js":    js,
		"explorer/packages/contract/src/y.gen.d.ts":  dts,
		"explorer/packages/contract/src/z.ts":        authored,
	} {
		put(t, dir, rel, []byte(body))
	}
	return filepath.Join(dir, "Taskfile.yml")
}

// TestTheFormatMemberReadsNoBuildOutputAndNoGeneratedFile: in a copied root
// with the repository's .prettierignore, explorer-format is green over
// explorer's dist/ and generated .js and .d.ts files, and still red on an
// unformatted authored .ts beside them, naming it alone. The control is the
// same root under an empty ignore file, where every planted file is listed:
// they are files Prettier would change. Risk: a push red on an explorer
// build's output, for a reason not in its diff.
func TestTheFormatMemberReadsNoBuildOutputAndNoGeneratedFile(t *testing.T) {
	t.Parallel()
	own, err := os.ReadFile(filepath.Join(root, ".prettierignore"))
	if err != nil {
		t.Fatal(err)
	}
	planted := []string{"dist/x.gen.js", "dist/x.gen.d.ts", "dist/plain.js", "src/y.gen.js", "src/y.gen.d.ts"}
	t.Run("formatted", func(t *testing.T) {
		t.Parallel()
		if out, ok := runTaskFrom(t, formatRoot(t, string(own), "const a = 1;\n"), "explorer-format", "FORMAT_DIRS=explorer"); !ok {
			t.Errorf("the build output and generated files beside a formatted file: want a pass, got:\n%s", out)
		}
	})
	t.Run("authored", func(t *testing.T) {
		t.Parallel()
		out, ok := runTaskFrom(t, formatRoot(t, string(own), "const a   =  1\n"), "explorer-format", "FORMAT_DIRS=explorer")
		if ok || !strings.Contains(out, "src/z.ts") {
			t.Errorf("an unformatted authored file: ok %v, want a failure naming src/z.ts:\n%s", ok, out)
		}
		for _, p := range planted {
			if strings.Contains(out, p) {
				t.Errorf("the check read %s, which the ignore file holds out:\n%s", p, out)
			}
		}
	})
	t.Run("control", func(t *testing.T) {
		t.Parallel()
		out, ok := runTaskFrom(t, formatRoot(t, "", "const a = 1;\n"), "explorer-format", "FORMAT_DIRS=explorer")
		if ok {
			t.Errorf("the planted files under an empty ignore file: want a failure, got a pass:\n%s", out)
		}
		for _, p := range planted {
			if !strings.Contains(out, p) {
				t.Errorf("under an empty ignore file, %s is not listed, so its plant tests nothing:\n%s", p, out)
			}
		}
	})
}

func TestTheBoardsMemberIsRedOnAPlantedEditAndGreenOnACleanCopy(t *testing.T) {
	copyDir := testenv.TempDir(t)
	copyTree(t, "docs/explorer-boards", copyDir)
	copyTree(t, "explorer/boards", copyDir)
	copyTree(t, "explorer/core", copyDir)
	if out, ok := runTask(t, "boards", "BOARDS_ROOT="+filepath.ToSlash(copyDir)); !ok {
		t.Fatalf("a clean copy: ok %v, output %q, want a pass counting its files", ok, out)
	}
	page := filepath.Join(copyDir, "docs", "explorer-boards", "canvas", "RulesDesktop.dc.html")
	b, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, append(b, "<!-- planted -->\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, ok := runTask(t, "boards", "BOARDS_ROOT="+filepath.ToSlash(copyDir)); ok || !strings.Contains(out, "canvas/ differs") {
		t.Errorf("an edited canvas page: ok %v, output %q, want a failure saying canvas/ differs", ok, out)
	}
	if err := os.WriteFile(page, b, 0o600); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(copyDir, "docs", "explorer-boards", "canvas", "RetiredViewDesktop.dc.html")
	if err := os.WriteFile(stray, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, ok := runTask(t, "boards", "BOARDS_ROOT="+filepath.ToSlash(copyDir)); ok || !strings.Contains(out, "Only in") || !strings.Contains(out, "RetiredViewDesktop.dc.html") {
		t.Errorf("a page no script writes: ok %v, output %q, want a failure naming the stray page", ok, out)
	}
	if err := os.Remove(stray); err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(copyDir, "explorer", "core", "parts.seed.yaml")
	s, err := os.ReadFile(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(seed, append(s, "# planted\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, ok := runTask(t, "boards", "BOARDS_ROOT="+filepath.ToSlash(copyDir)); ok || !strings.Contains(out, "seed differs") {
		t.Errorf("an edited seed: ok %v, output %q, want a failure saying the seed differs", ok, out)
	}
}
