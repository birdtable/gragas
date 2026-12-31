package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/host/term"
)

// TestAsideKeepsAFoldersNameToOneShownLine: an error that names a folder
// whose name holds an ESC and a newline, joined with a second, is one line on
// the writer, both characters escaped.
func TestAsideKeepsAFoldersNameToOneShownLine(t *testing.T) {
	t.Parallel()
	name := "made\x1bup\nfolder"
	_, missing := os.Open(filepath.Join(testenv.TempDir(t), name))
	if missing == nil {
		t.Fatal("the folder opened; want an error that names it")
	}
	var out bytes.Buffer
	aside(&out, "gragas: not removed:", errors.Join(missing, errors.New("second")))
	got := out.Bytes()
	if bytes.ContainsRune(got, '\x1b') || bytes.Count(got, []byte("\n")) != 1 || !bytes.HasSuffix(got, []byte("\n")) {
		t.Errorf("said %q; want one line and no ESC", got)
	}
	for _, want := range []string{"gragas: not removed: ", term.Strip(name), term.Strip("\n") + "second"} {
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("said %q; want %q in it", got, want)
		}
	}
}
