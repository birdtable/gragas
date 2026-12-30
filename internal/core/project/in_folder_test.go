package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestInFolderCountsAGlobFromTheProjectsFolder. Risk: a rule reaches no file of
// a project in a folder, or a neighbour's files.
func TestInFolderCountsAGlobFromTheProjectsFolder(t *testing.T) {
	t.Parallel()
	match := project.InFolder("svc", project.PathGlob)
	for _, c := range []struct {
		glob, at string
		want     bool
	}{
		{"src/**", "svc/src/a.go", true},
		{"src/**", "src/a.go", false},
		{"src/**", "svc2/src/a.go", false},
		{"**/*.go", "other/a.go", false},
		{"*.go", "svc/a.go", true},
		{"*.go", "svc/src/a.go", false},
		{"**", "svc", true},
		{"**", "", false},
		{".github/**", ".github/workflows/a.yml", true},
		{".github/**", "svc/.github/workflows/a.yml", false},
	} {
		if got := match(c.glob, c.at); got != c.want {
			t.Errorf("%s on %q: %v, want %v", c.glob, c.at, got, c.want)
		}
	}
	for _, root := range []string{"", "."} {
		if !project.InFolder(root, project.PathGlob)("src/**", "src/a.go") {
			t.Errorf("a project at %q: src/** misses src/a.go", root)
		}
	}
}
