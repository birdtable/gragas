package internal

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// explorer/.prettierrc.yaml is the format the explorer's files are held to, so
// the pinned Prettier is run over fixtures with it: a config whose values the
// tool does not hold is a broken one. Prettier is a node tool, so it is run by
// the pinned node that task tools places, from a copy of its folder in a root of
// the test's own, and held to the version tools.yaml says. Every run has the
// same argv: the files and the config change, never the command.

const prettierConfig = "explorer/.prettierrc.yaml"

// prettierRoot is a new root holding a copy of the pinned Prettier, with the
// pinned node first on PATH and both held to tools.yaml's versions.
func prettierRoot(t *testing.T) string {
	t.Helper()
	node, nodeSays := pinnedProgram(t, "node")
	saysItsPin(t, node, nodeSays, exec.CommandContext(t.Context(), "node", "--version"))
	says, _, err := toolPin(lintDoc(t, "tools.yaml"), "prettier")
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	copyTree(t, "tools/.node/node_modules/prettier", dir)
	cmd := exec.CommandContext(t.Context(), "node", "tools/.node/node_modules/prettier/bin/prettier.cjs", "--version")
	out, err := runIn(t, node, dir, cmd)
	if err != nil || !strings.Contains(out, says) {
		t.Fatalf("the copy of Prettier does not say tools.yaml's %q (%v):\n%s", says, err, out)
	}
	return dir
}

// prettierLists runs the check of the member over x.ts of the root, with the
// config files the root holds, and reports whether the file is one Prettier
// would change.
func prettierLists(t *testing.T, dir string) (string, bool) {
	t.Helper()
	node, _ := pinnedProgram(t, "node")
	cmd := exec.CommandContext(t.Context(), "node", "tools/.node/node_modules/prettier/bin/prettier.cjs", "--no-editorconfig", "--list-different", "x.ts")
	out, err := runIn(t, node, dir, cmd)
	if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
		t.Fatalf("prettier did not run: %v\n%s", err, out)
	}
	return out, err == nil
}

func put1(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func prettierText(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(prettierConfig)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const prettierGood = "const a = \"x\";\nconst total = add(\n  veryLongArgumentNumberOne,\n  veryLongArgumentNumberTwo,\n  veryLongArgumentNumberThree,\n);\n"

// TestTheExplorersPrettierConfigHoldsEachOfItsKeys: a file formatted to the
// config passes, and for each key a file that differs in that key alone is
// listed, so each value is one Prettier reads and holds. The controls turn a key
// to another value, under which its plant passes: the plant is a file that key
// decides.
func TestTheExplorersPrettierConfigHoldsEachOfItsKeys(t *testing.T) {
	dir := prettierRoot(t)
	put1(t, dir, ".prettierrc.yaml", prettierText(t))
	for name, body := range map[string]string{
		"the formatted file": prettierGood,
		"arrow parens kept":  "const f = (x) => x;\n",
	} {
		put1(t, dir, "x.ts", body)
		if out, ok := prettierLists(t, dir); !ok {
			t.Errorf("%s is listed under the config:\n%s", name, out)
		}
	}
	plants := map[string]string{
		"semi":     strings.ReplaceAll(prettierGood, ";", ""),
		"quotes":   strings.Replace(prettierGood, "\"x\"", "'x'", 1),
		"trailing": strings.Replace(prettierGood, "Three,\n", "Three\n", 1),
		"tabs":     strings.ReplaceAll(prettierGood, "  very", "\tvery"),
		"crlf":     strings.ReplaceAll(prettierGood, "\n", "\r\n"),
		"width":    "const a = add(veryLongArgumentNumberOne, veryLongArgumentNumberTwo, veryLongArgumentNumberThree);\n",
		"arrow":    "const f = x => x;\n",
		"indent":   strings.ReplaceAll(prettierGood, "  very", "    very"),
		"props":    "const a = { \"b\": 1 };\n",
		"spacing":  "const a = {b: 1};\n",
	}
	for key, body := range plants {
		put1(t, dir, "x.ts", body)
		if out, ok := prettierLists(t, dir); ok || !strings.Contains(out, "x.ts") {
			t.Errorf("the %s plant: ok %v, want it listed (a key of the config is not held):\n%s", key, ok, out)
		}
	}
	// The controls: a key set to another value takes its plant.
	for key, turn := range map[string][2]string{
		"semi":    {"semi: true", "semi: false"},
		"indent":  {"tabWidth: 2", "tabWidth: 4"},
		"props":   {"quoteProps: as-needed", "quoteProps: preserve"},
		"spacing": {"bracketSpacing: true", "bracketSpacing: false"},
	} {
		turned := strings.Replace(prettierText(t), turn[0], turn[1], 1)
		if turned == prettierText(t) {
			t.Fatalf("the config holds no %q to turn", turn[0])
		}
		put1(t, dir, ".prettierrc.yaml", turned)
		put1(t, dir, "x.ts", plants[key])
		if out, ok := prettierLists(t, dir); !ok {
			t.Errorf("%q does not take the %s plant, so the plant tests nothing:\n%s", turn[1], key, out)
		}
	}
}
