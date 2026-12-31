package repotest_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/repo/repotest"
)

// TestListLeavesOutNoEntry: an empty folder, a hidden file and a link are all
// in the answer. Risk: a test that proves something is not there, passing
// because the listing never showed it.
func TestListLeavesOutNoEntry(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, ".hidden", filepath.Join(dir, "link"))
	var got []string
	for _, e := range repotest.List(t, dir, "") {
		got = append(got, e.Path)
	}
	if want := []string{".hidden", "empty", "link"}; !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
}
