package coreapi

import (
	"slices"
	"strings"
	"testing"
)

// TestOnlyAConfigUnderTheProjectsFolderIsBelow: in a project of a folder of
// its repository, a config that was looked for and not found is none, one
// above the project's folder governs as its top one does, and one under the
// folder is below. Planted: the missing one kept and the one above taken as
// below (the first two cases red).
func TestOnlyAConfigUnderTheProjectsFolderIsBelow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		config       saidConfig
		roots, below []string
	}{
		"none there":       {config: saidConfig{file: "gone/tsconfig.json"}},
		"above the folder": {config: saidConfig{file: "tsconfig.json"}, roots: []string{"tsconfig.json"}},
		"at its top":       {config: saidConfig{file: "svc/tsconfig.json"}, roots: []string{"svc/tsconfig.json"}},
		"under it":         {config: saidConfig{file: "svc/web/tsconfig.json"}, below: []string{"svc/web"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			roots, below := topAndBelow([]saidConfig{c.config}, []string{"tsconfig.json"}, "svc", func(file string) bool { return !strings.HasPrefix(file, "gone/") })
			var at, under []string
			for _, r := range roots {
				at = append(at, r.file)
			}
			for dir := range below {
				under = append(under, dir)
			}
			if !slices.Equal(at, c.roots) || !slices.Equal(under, c.below) {
				t.Errorf("top %q below %q, want %q and %q", at, under, c.roots, c.below)
			}
		})
	}
}
