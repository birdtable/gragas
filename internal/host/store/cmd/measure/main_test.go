package main

import (
	"os"
	"path/filepath"
	"testing"
)

// gen makes the fixture folder itself: ci-store.sh names a folder that does
// not exist yet, so a gen that needs it to be there stops the measurement at
// its first step.
// Risk: gen opens the folder before it makes it.
func TestGenMakesTheFolderItWritesInto(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "rules")
	if err := gen(dir, 120); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*", "*.jsonl"))
	if err != nil || len(files) != 3 {
		t.Fatalf("%d files written, want 3 (120 rules, 50 a file): %v", len(files), err)
	}
	if b, err := os.ReadFile(files[0]); err != nil || len(b) == 0 {
		t.Fatalf("an empty file or a read error: %v", err)
	}
}
