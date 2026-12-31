package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// TestARulebookInALinkedWorktreeIsReleasedAsFromItsRepository: at the top of a
// linked git worktree .git is a file. validate reads the rulebook there, and
// release writes the folder it writes from the repository, file for file, the
// bundle with its digests too, and none is git's.
// Risk: a rulebook kept in a worktree can't be read; or the file, which names a
// folder of this machine, is in a release.
func TestARulebookInALinkedWorktreeIsReleasedAsFromItsRepository(t *testing.T) {
	t.Parallel()
	env := switchEnv(t)
	files := projectBook()
	// a release names the oldest gragas that reads it: here the built binary's own
	files["rulebook.json"] = strings.Replace(files["rulebook.json"], `"name":"example"`, `"min_engine":"1.2.3","name":"example"`, 1)
	book := testenv.TempDir(t)
	gitIn(t, book, env, "init", "-q")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	put(t, book, files)
	commitAll(t, book, env)
	linked := filepath.Join(testenv.TempDir(t), "linked")
	gitIn(t, book, env, "worktree", "add", "-q", "--detach", linked)
	if info, err := os.Lstat(filepath.Join(linked, ".git")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("control: .git of a linked worktree is %v (%v); want a file", info, err)
	}
	released := func(dir string) map[string]string {
		ends(t, "validate", run(t, dir, env, "validate"), 0, "0 findings")
		out := testenv.TempDir(t)
		ends(t, "release", run(t, dir, env, "release", "--releases", out, "--apply"), 0, "done")
		got := folderFiles(t, filepath.Join(out, "1.0.0"))
		for p, data := range got {
			got[p] = dayShown.ReplaceAllString(data, "<day>")
		}
		return got
	}
	want, got := released(book), released(linked)
	if _, held := got[".git"]; held || len(got) == 0 || !maps.Equal(got, want) {
		t.Errorf("the release from the worktree holds %d files, .git among them: %v; want the %d of the repository's, each the same", len(got), held, len(want))
	}
}
