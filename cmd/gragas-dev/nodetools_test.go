package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/host/treepin"
)

// TestANodeToolsPackageIsHeldToItsPin holds that a "from: node" row's sha256
// is of the installed package: a file changed or added is refused, and what
// pnpm puts in node_modules is no part of it.
func TestANodeToolsPackageIsHeldToItsPin(t *testing.T) {
	t.Parallel()
	tree := testenv.TempDir(t)
	put(t, tree, "node_modules/p/bin/p.js", "one\n")
	sum, err := treepin.Package(filepath.Join(tree, "node_modules", "p"))
	if err != nil {
		t.Fatal(err)
	}
	rows := []byte("tools:\n  - id: p\n    from: node\n    package: p\n    platforms:\n      planted/one: {sha256: " + sum + "}\n")
	held := func(what string, want bool) {
		t.Helper()
		got := nodeToolProblems(rows, tree, "planted/one")
		if want && len(got) != 0 || !want && (len(got) != 1 || !strings.Contains(got[0], "the node tool p's installed package has sha256 ")) {
			t.Errorf("%s: %q", what, got)
		}
	}
	held("the measured package", true)
	put(t, tree, "node_modules/p/node_modules/.bin/q", "a command pnpm links\n")
	held("a command under node_modules", true)
	put(t, tree, "node_modules/p/added.js", "two\n")
	held("a file added", false)
	// The added file goes first, so the change alone is what the next case sees.
	if err := os.Remove(filepath.Join(tree, "node_modules", "p", "added.js")); err != nil {
		t.Fatal(err)
	}
	held("the added file taken away", true)
	put(t, tree, "node_modules/p/bin/p.js", "changed\n")
	held("a file changed", false)
	if got := nodeToolProblems(rows, tree, "planted/two"); len(got) != 1 || !strings.Contains(got[0], "pins no sha256 for planted/two") {
		t.Errorf("a platform with no pin: %q", got)
	}
}
