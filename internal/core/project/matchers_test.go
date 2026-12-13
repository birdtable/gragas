package project_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func mustMatchers(t *testing.T, rows ...project.Matcher) project.Matchers {
	t.Helper()
	m, err := project.NewMatchers(rows)
	if err != nil {
		t.Fatalf("NewMatchers = %v", err)
	}
	return m
}

// TestAPathMatcherMeansTheDepthItWrites: **/go.mod holds the root go.mod and one
// at any depth, *.go holds a root file alone and never a/b/c.go, and each row
// names the matcher and the path it read. Planted: a * that crosses a slash
// (the a/b/c.go row red), a **/ that wants a folder (the root row red).
func TestAPathMatcherMeansTheDepthItWrites(t *testing.T) {
	t.Parallel()
	m := mustMatchers(t,
		project.Matcher{ID: 1, Tag: "go-module", Evidence: project.EvidencePath, Pattern: "**/go.mod"},
		project.Matcher{ID: 2, Tag: "root-go", Evidence: project.EvidencePath, Pattern: "*.go"},
		project.Matcher{ID: 3, Tag: "any-go", Evidence: project.EvidencePath, Pattern: "**/*.go"},
	)
	got := m.Tag(project.Facts{Paths: []string{"a/b/c.go", "go.mod", "main.go", "svc/go.mod"}}).Files
	want := []project.FileTag{
		{Path: "a/b/c.go", Tag: "any-go", Matcher: 3, Evidence: "a/b/c.go"},
		{Path: "go.mod", Tag: "go-module", Matcher: 1, Evidence: "go.mod"},
		{Path: "main.go", Tag: "any-go", Matcher: 3, Evidence: "main.go"},
		{Path: "main.go", Tag: "root-go", Matcher: 2, Evidence: "main.go"},
		{Path: "svc/go.mod", Tag: "go-module", Matcher: 1, Evidence: "svc/go.mod"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("file tags = %v, want %v", got, want)
	}
}

// TestThePackageEvidenceIsOneRowForATagWithItsMatcher: a file present, a
// dependency and a declared name each give the project its tag once, naming
// the matcher and what it read; a missing fact gives none. Planted: a
// dependency matched by prefix (the near-name row red).
func TestThePackageEvidenceIsOneRowForATagWithItsMatcher(t *testing.T) {
	t.Parallel()
	m := mustMatchers(t,
		project.Matcher{ID: 10, Tag: "docker", Evidence: project.EvidenceFilePresent, Pattern: "**/Dockerfile"},
		project.Matcher{ID: 11, Tag: "docker", Evidence: project.EvidenceFilePresent, Pattern: "docker/**"},
		project.Matcher{ID: 12, Tag: "cobra", Evidence: project.EvidenceDependency, Name: "github.com/spf13/cobra"},
		project.Matcher{ID: 13, Tag: "pflag", Evidence: project.EvidenceDependency, Name: "github.com/spf13/pflag"},
		project.Matcher{ID: 14, Tag: "service", Evidence: project.EvidenceDeclared, Name: "service"},
		project.Matcher{ID: 15, Tag: "library", Evidence: project.EvidenceDeclared, Name: "library"},
	)
	got := m.Tag(project.Facts{
		Paths:        []string{"build/Dockerfile", "docker/x"},
		Dependencies: []project.Dependency{{Name: "github.com/spf13/cobra", Version: "v1.9.0", Ecosystem: "go"}, {Name: "github.com/spf13/pflag-extra", Version: "v1", Ecosystem: "go"}},
		Declared:     []string{"service"},
	}).Packages
	want := []project.PackageTag{
		{Tag: "cobra", Matcher: 12, Evidence: "github.com/spf13/cobra v1.9.0"},
		{Tag: "docker", Matcher: 10, Evidence: "build/Dockerfile"},
		{Tag: "service", Matcher: 14, Evidence: "service"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("package tags = %v, want %v", got, want)
	}
}

// TestARowThatIsNoMatcherIsRefused: no tag, an evidence of no kind, a path with
// no pattern or one outside the grammar, a dependency with no name. Planted:
// NewMatchers judging nothing (every row red).
func TestARowThatIsNoMatcherIsRefused(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]project.Matcher{
		"no tag":          {Evidence: project.EvidencePath, Pattern: "**/x"},
		"no kind":         {Tag: "t", Evidence: "content", Pattern: "x"},
		"no pattern":      {Tag: "t", Evidence: project.EvidencePath},
		"outside grammar": {Tag: "t", Evidence: project.EvidenceFilePresent, Pattern: "{a,b}"},
		"no name":         {Tag: "t", Evidence: project.EvidenceDependency},
	} {
		if _, err := project.NewMatchers([]project.Matcher{row}); !errors.Is(err, project.ErrMatcher) {
			t.Errorf("%s: NewMatchers = %v, want ErrMatcher", name, err)
		}
	}
}

// TestManyPathsAgainstManyPatternsGiveEachFileItsRow: 4,406 paths against 93
// patterns, each path under one pattern's folder, give 4,406 rows, each naming
// the one matcher of its folder. The bound is a count of rows, never seconds.
// Planted: a pattern that holds every path (the count and the matcher red).
func TestManyPathsAgainstManyPatternsGiveEachFileItsRow(t *testing.T) {
	t.Parallel()
	var rows []project.Matcher
	for i := 0; i < 93; i++ {
		rows = append(rows, project.Matcher{ID: int64(i + 1), Tag: fmt.Sprintf("t%02d", i), Evidence: project.EvidencePath, Pattern: fmt.Sprintf("pkg%02d/**/*.go", i)})
	}
	var paths []string
	for j := 0; j < 4406; j++ {
		paths = append(paths, fmt.Sprintf("pkg%02d/sub/f%d.go", j%93, j))
	}
	got := mustMatchers(t, rows...).Tag(project.Facts{Paths: paths}).Files
	if len(got) != 4406 {
		t.Fatalf("rows = %d, want 4406", len(got))
	}
	for _, r := range got {
		if want := fmt.Sprintf("pkg%s/", r.Tag[1:]); r.Path[:len(want)] != want || r.Matcher != int64(atoi(r.Tag[1:])+1) {
			t.Fatalf("row %v is not of its folder's matcher", r)
		}
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// TestWalkIsTheFilesOfTheRootBelowTheTree: the walk goes through Tree.List and
// names files only, sorted. Planted: a folder listed as a path (the row red).
func TestWalkIsTheFilesOfTheRootBelowTheTree(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed(".", map[string]string{"go.mod": "m", "a/b/c.go": "x", "a/d.txt": "y"})
	got, err := project.Walk(w.Ports().Tree, root, model.Every)
	if want := []string{"a/b/c.go", "a/d.txt", "go.mod"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("Walk = %v, %v; want %v", got, err, want)
	}
}
