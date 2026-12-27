package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestDiscardSaysWhichFolderGoesBeforeItIsRemoved: Discard tells Config.LetGo of
// the folder while it is still there, removes nothing when LetGo fails, and
// says nothing of a folder it refuses. Planted failure: LetGo called after
// the removal, or its error dropped.
func TestDiscardSaysWhichFolderGoesBeforeItIsRemoved(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	held := errors.New("still read")
	var told []string
	var there []bool
	answer := held
	g, err := git.New(git.Config{Git: configtest.Git(t), Releases: w.rels, Home: w.home, Run: "run-1", LetGo: func(dir string) error {
		_, err := os.Lstat(dir)
		told, there = append(told, dir), append(there, err == nil)
		return answer
	}})
	if err != nil {
		t.Fatal(err)
	}
	dir := versions(t, map[string]string{"bundle.json": "{}"})
	root, err := g.Fetch(t.Context(), dir, "v1.2.3")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if err := g.Discard(t.Context(), model.Root(filepath.ToSlash(w.rels))); !errors.Is(err, port.ErrOutside) || len(told) != 0 {
		t.Errorf("Discard of the cache itself = %v, told of %q; want port.ErrOutside and nothing told", err, told)
	}
	if err := g.Discard(t.Context(), root); !errors.Is(err, held) {
		t.Errorf("Discard of a folder still read = %v; want LetGo's error", err)
	}
	if _, err := os.Lstat(string(root)); err != nil {
		t.Fatalf("the folder is not there after a Discard that failed: %v", err)
	}
	answer = nil
	if err := g.Discard(t.Context(), root); err != nil {
		t.Errorf("Discard = %v; want nil", err)
	}
	if _, err := os.Lstat(string(root)); !os.IsNotExist(err) {
		t.Errorf("the folder is still there after Discard: %v", err)
	}
	if len(told) != 2 || told[0] != string(root) || told[1] != string(root) || !there[0] || !there[1] {
		t.Errorf("LetGo was told of %q, there %v; want %s twice, there each time", told, there, root)
	}
	// a fetch says nothing of a folder it first places, and says the one it replaces
	told = nil
	for range 2 {
		if _, err := g.Fetch(t.Context(), dir, "v1.2.3"); err != nil {
			t.Fatalf("Fetch: %v", err)
		}
	}
	if len(told) != 1 || told[0] != string(root) {
		t.Errorf("two fetches told LetGo of %q; want %s once", told, root)
	}
}
