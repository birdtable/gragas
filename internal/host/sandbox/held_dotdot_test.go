package sandbox_test

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"

	gosandbox "github.com/birdtable/go-proc/sandbox"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/sandbox"
)

// TestTheHeldChildRefusesAFolderWithDots: a folder of the argv that holds
// ".." is usage, the block is never asked for and nothing is written; a name
// that only begins with two dots is a plain name, and is handed to the block.
func TestTheHeldChildRefusesAFolderWithDots(t *testing.T) {
	t.Parallel()
	for name, given := range map[string]func(dir string) string{
		"in the middle": func(dir string) string { return filepath.ToSlash(dir) + "/gone/../kept" },
		"at the end":    func(dir string) string { return filepath.ToSlash(dir) + "/gone/.." },
		"above the root": func(dir string) string {
			top := dir
			for filepath.Dir(top) != top {
				top = filepath.Dir(top)
			}
			rest, err := filepath.Rel(top, dir)
			if err != nil {
				t.Fatal(err)
			}
			return filepath.ToSlash(top) + "../../" + filepath.ToSlash(rest)
		},
	} {
		for _, list := range []string{"read-write", "read-only"} {
			c := newHeld(t)
			h := c.h
			if list == "read-write" {
				h.ReadWrite = []string{filepath.FromSlash(given(h.ReadWrite[0]))}
			} else {
				h.ReadOnly = []string{filepath.FromSlash(given(h.ReadOnly[0]))}
			}
			asked := false
			block := func(gosandbox.Folders, string, []string, []string) error { asked = true; return nil }
			if code := sandbox.Child(h.Argv()[1:], nil, c.setenv, &bytes.Buffer{}, block); code != exit.Usage || asked || c.answer(t) != "" {
				t.Errorf("%s, %s: Child = %d, block asked %v, code file %q; want usage, no block and nothing written", name, list, code, asked, c.answer(t))
			}
		}
	}

	c := newHeld(t)
	h := c.h
	h.ReadWrite = []string{filepath.Join(h.ReadWrite[0], "..name")}
	var got []string
	block := func(f gosandbox.Folders, _ string, _, _ []string) error {
		got = f.ReadWrite
		return gosandbox.ErrNoBlock
	}
	sandbox.Child(h.Argv()[1:], nil, c.setenv, &bytes.Buffer{}, block)
	if !slices.Equal(got, h.ReadWrite) || c.answer(t) != string(exit.HeldNoBlock) {
		t.Errorf("a name of two dots first: the block was handed %q, code file %q; want %q", got, c.answer(t), h.ReadWrite)
	}
}
