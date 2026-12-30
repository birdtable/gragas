package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAddPlacedNamesTheFoldersFromWhereTheRunStarted: each folder is named from
// the folder the run started in, and a folder whose name is hidden is not named.
//
// Risk: a pasted line that finds nothing, or shows a listed name.
func TestAddPlacedNamesTheFoldersFromWhereTheRunStarted(t *testing.T) {
	t.Parallel()
	mask := func(s string) string { return strings.ReplaceAll(s, "acme", "<name>") }
	for name, c := range map[string]struct {
		here    string
		wrote   []string
		folders []string
		hidden  bool
	}{
		"none placed":         {here: "/r", wrote: []string{"a.yaml"}},
		"the root and a part": {here: "/r", wrote: []string{".gragas/presets/a/x", ".gragas/presets/b/y", "web/.gragas/presets/a/z"}, folders: []string{".gragas/presets", "web/.gragas/presets"}},
		"from below":          {here: "/r/web/src", wrote: []string{".gragas/presets/a/x", "web/.gragas/presets/a/z"}, folders: []string{"../../.gragas/presets", "../.gragas/presets"}},
		"a hidden name":       {here: "/r", wrote: []string{".gragas/presets/a/x", "acme/.gragas/presets/a/z"}, hidden: true},
	} {
		if folders, hidden := addPlaced("/r", model.Root(c.here), c.wrote, mask, func(string) bool { return false }); !slices.Equal(folders, c.folders) || hidden != c.hidden {
			t.Errorf("%s: %q, %v; want %q, %v", name, folders, hidden, c.folders, c.hidden)
		}
	}
}
