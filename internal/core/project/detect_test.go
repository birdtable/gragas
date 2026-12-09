package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestDetectKindsReadsTheFilesAndOnlyTheirShape: each signal shows its kind
// when it is the right shape, and a file where a folder belongs shows none.
// Planted failure: DetectKinds not looking at Dir.
func TestDetectKindsReadsTheFilesAndOnlyTheirShape(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"nothing":      {map[string]string{"a.txt": "x"}, nil},
		"go and node":  {map[string]string{"go.mod": "m", "package.json": "{}"}, []string{"go", "node"}},
		"folders":      {map[string]string{"migrations/1.sql": "x", "infrastructure/main.tf": "x"}, []string{"database", "infrastructure"}},
		"file as dir":  {map[string]string{"migrations": "x"}, nil},
		"folder as go": {map[string]string{"go.mod/x": "x"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed(".", tc.files)
			got, err := project.DetectKinds(w.Ports().Tree, root)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}
