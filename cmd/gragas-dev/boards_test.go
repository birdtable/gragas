package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestTheBoardsCheckIsRedOnATreeWithNothingToRebuild holds the fail closed: a root with
// no Relations page in canvas/ is an error, never a pass.
func TestTheBoardsCheckIsRedOnATreeWithNothingToRebuild(t *testing.T) {
	t.Parallel()
	root := testenv.TempDir(t)
	for _, d := range []string{"explorer/boards", "docs/explorer-boards/canvas", "explorer/core"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	node, err := os.Executable() // any program that exists: the check stops before it runs one
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := runBoards(t.Context(), os.Environ(), []string{"check", "--node", node, "-C", root}, &out, &errs); code != exitFailed {
		t.Errorf("an empty tree: exit %d, %q%q; want red", code, out.String(), errs.String())
	}
	if code := runBoards(t.Context(), os.Environ(), []string{"check", "-C", root}, &out, &errs); code != exitUsage {
		t.Errorf("no --node: exit %d, want usage", code)
	}
}
