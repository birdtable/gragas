package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-shell/shell"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestRestoreNamesTheCopyTheFileJournalStored: over the host's own file
// journal, a run replaces a file and ends; the line restore prints names a
// file that exists in the state folder and holds the copy's bytes. This is the
// one place the restore's naming of a copy is held to the adapter's. Risk: a
// printed line that points at nothing.
func TestRestoreNamesTheCopyTheFileJournalStored(t *testing.T) {
	t.Parallel()
	dir, state := testenv.TempDir(t), filepath.Join(testenv.TempDir(t), "state")
	filestest.WriteFile(t, filepath.Join(dir, "a.txt"), []byte("old"))
	ports := testWorld(t, nil, config.Config{StateDir: state})
	root := opened(t, ports, dir)
	c, err := ports.FileJournal.Begin(root, "r1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Replace("a.txt", []byte("new"), ""); err != nil {
		t.Fatal(err)
	}
	if err := c.Done(); err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.JournalRestore(t.Context(), ports, root, coreapi.RestoreAsk{Run: "r1", StateDir: state}, func(argv []string) (string, error) { return shell.Quote(shell.POSIX, argv) })
	if err != nil || len(got.Lines) != 1 {
		t.Fatalf("restore: %v, lines %q", err, got.Lines)
	}
	fields := strings.Fields(got.Lines[0])
	if len(fields) != 4 || fields[0] != "cp" || fields[1] != "--" || fields[3] != "a.txt" {
		t.Fatalf("the line is %q, want cp -- <copy> a.txt", got.Lines[0])
	}
	// The line is a shell line, so a path with a character outside the plain set is one quoted word.
	if b, err := os.ReadFile(strings.Trim(fields[2], "'")); err != nil || string(b) != "old" {
		t.Errorf("the named copy holds %q (%v), want the bytes the journal kept", b, err)
	}
}
