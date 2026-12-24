package coreapi

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFileNotCountedHaltsWhereIgnoreLinesAreRead. Risk: with no rule of the
// counts, a changed file that was not read may hold a new comment on a must
// rule, and the check ends done.
func TestAFileNotCountedHaltsWhereIgnoreLinesAreRead(t *testing.T) {
	t.Parallel()
	work := map[string]string{"a.go": strings.Repeat("a", 9<<20)}
	w := porttest.NewWorld(t)
	root := w.Seed("repo", work)
	w.SeedRepo(root, porttest.Repo{Index: work,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{"a.go": "a"}}}})
	for _, tc := range []struct {
		name  string
		lines *ignoreLines
		halts bool
	}{
		{"no ignore line is read", nil, false},
		{"ignore lines are read", &ignoreLines{}, true},
	} {
		got := CheckRepo(t.Context(), RepoAudit{
			History: w.Ports().History, FileNames: w.Ports().FileNames, Root: root,
			Src:      fstest.MapFS{"a.go": &fstest.MapFile{Data: []byte(work["a.go"])}},
			Counting: Countings([]Reader{{Tool: "lint", Directive: "nolint"}}), Lines: tc.lines,
		})
		if halted := len((model.ProjectCheck{NotChecked: got.Unjudged}).Unjudged()) > 0; halted != tc.halts {
			t.Errorf("%s: halting %v, rows %v", tc.name, got.Unjudged, got.NotChecked)
		}
	}
}
