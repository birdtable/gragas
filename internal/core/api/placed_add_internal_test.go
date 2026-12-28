package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAddPlacedIsALineToPasteWhereTheRunStarted: the folders are named from the
// folder the run started in, each as one word of a shell, and a folder whose
// name is hidden gets no line.
//
// Risk: a pasted line that runs what a folder's name holds, or finds nothing.
func TestAddPlacedIsALineToPasteWhereTheRunStarted(t *testing.T) {
	t.Parallel()
	mask := func(s string) string { return strings.ReplaceAll(s, "acme", "<name>") }
	for name, c := range map[string]struct {
		here   string
		wrote  []string
		line   string
		hidden bool
	}{
		"none placed":         {here: "/r", wrote: []string{"a.yaml"}},
		"the root and a part": {here: "/r", wrote: []string{".gragas/presets/a/x", ".gragas/presets/b/y", "web/.gragas/presets/a/z"}, line: "git add -- .gragas/presets web/.gragas/presets"},
		"from below":          {here: "/r/web/src", wrote: []string{".gragas/presets/a/x", "web/.gragas/presets/a/z"}, line: "git add -- ../../.gragas/presets ../.gragas/presets"},
		"a shell's words":     {here: "/r", wrote: []string{"$(x) it's/.gragas/presets/a/z"}, line: `git add -- '$(x) it'\''s/.gragas/presets'`},
		"a hidden name":       {here: "/r", wrote: []string{".gragas/presets/a/x", "acme/.gragas/presets/a/z"}, hidden: true},
	} {
		if line, hidden := addPlaced("/r", model.Root(c.here), c.wrote, mask); line != c.line || hidden != c.hidden {
			t.Errorf("%s: %q, %v; want %q, %v", name, line, hidden, c.line, c.hidden)
		}
	}
}
