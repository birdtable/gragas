package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-proc/proc"
)

// eslintProject is the prove project with the ESLint of tools/.node, installed
// from its lock file with scripts off, copied into its node_modules, and the
// stand-in plugin resolving from there, its program running that ESLint.
func eslintProject(t *testing.T, bad string) (dir string, env map[string]string) {
	t.Helper()
	dir, env = promoteRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	installed := filepath.Join(moduleRoot(), "tools", ".node", "node_modules")
	entries, err := os.ReadDir(installed)
	if err != nil {
		t.Fatalf("the node tools are not installed (task tools): %v", err)
	}
	for _, e := range entries {
		if name := e.Name(); e.IsDir() && !strings.HasPrefix(name, ".") && name != "prettier" {
			if err := os.CopyFS(filepath.Join(dir, "node_modules", name), os.DirFS(filepath.Join(installed, name))); err != nil {
				t.Fatal(err)
			}
		}
	}
	node := filepath.Join(moduleRoot(), ".tools", "bin", proc.LocalFileName("node"))
	members := `"resolve_from": "node_modules", "wiring": {"install": ["npm", "install", "--save-exact", "eslint@10.13.0", "typescript@6.0.3"]}, `
	by := proofBy{
		good: "const a = 1;\n", bad: bad, members: members, prog: "./internal/journeys/testdata/eslintrun",
		beside: func(tools string) { filestest.WriteFile(t, filepath.Join(tools, "node.txt"), []byte(node)) },
	}
	serveProofWith(t, dir, env["GRAGAS_CONFIG"], by, func(args ...string) result { return run(t, dir, env, args...) })
	return dir, env
}

// One pair proven by ESLint itself, loaded by node from the folder prove links
// into its scratch folder: the good side is clean and the bad side is found,
// and a bad side ESLint does not find fails.
// Risk: a proof of an npm tool that runs only where a test fakes the tool.
func TestProveRunsAnESLintPairFromTheLinkedFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		bad, result string
		code        int
	}{
		"the bad side is found":     {"var a = 1;\n", `"pass"`, 0},
		"the bad side is not found": {"let a = 1;\n", `"fail"`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, env := eslintProject(t, c.bad)
			bare := run(t, dir, env, "prove", "--apply")
			if grid := gridAt(t, dir); bare.code != 1 || !strings.Contains(bare.stdout+bare.stderr, "not run: it loads code from") || strings.Contains(grid, `"pass"`) {
				t.Errorf("prove with no level: exit %d, want findings, the reason and no cell passed\n%s%s\n%s", bare.code, bare.stdout, bare.stderr, grid)
			}
			r := run(t, dir, env, "prove", "--apply", "--level", "isolated")
			if grid := gridAt(t, dir); r.code != c.code || !strings.Contains(grid, c.result) {
				t.Errorf("prove: exit %d, want %d and a cell %s\n%s%s\n%s", r.code, c.code, c.result, r.stdout, r.stderr, grid)
			}
		})
	}
}
