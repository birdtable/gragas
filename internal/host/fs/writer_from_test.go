package fs_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"

	testenv "github.com/birdtable/go-testkit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReplaceFromStreamsUnderReplacesRules: ReplaceFrom is Replace with its
// bytes read from a source, so the file holds what the source gave, keeps
// the old file's mode, leaves nothing aside, and refuses a folder at the path
// as Replace does. Risk: the streaming form, the store's speed copy's, made
// a write that drops the old file's mode or leaves its temp file behind.
func TestAReplaceFromStreamsUnderReplacesRules(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	write(t, dir, map[string]string{"f": "old", "folder/a": "a"})
	p := filepath.Join(dir, "f")
	if err := os.Chmod(p, 0o640); err != nil {
		t.Fatal(err)
	}
	owner := ownerOf(t, p)
	me, err := trust.Account()
	if err != nil || me == "" {
		t.Fatalf("trust.Account = %q, %v", me, err)
	}
	tr, w, root := opened(t, dir)

	err = w.ReplaceFrom(root, "f", strings.NewReader("new from a source"))

	if owner != me {
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("ReplaceFrom over a file %s owns, run as %s = %v, want go-files' ErrNoOwner", owner, me, err)
		}
		holdsFile(t, tr, root, "f", "old")
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	holdsFile(t, tr, root, "f", "new from a source")
	trusttest.Perm(t, p, 0o640)
	if got := names(t, dir); !slices.Equal(got, []string{"f", "folder"}) {
		t.Errorf("the folder holds %v, want only f and folder", got)
	}
	if err := w.ReplaceFrom(root, "folder", strings.NewReader("x")); err == nil {
		t.Error("ReplaceFrom wrote over a folder")
	}
	holdsFile(t, tr, root, "folder/a", "a")
}

// TestAReplaceFromWithNoSourceMakesNothing: a nil source is refused, matching
// fs.ErrInvalid, before the path is walked or a folder made, so a deep path
// leaves no folder behind. Risk: the refusal left to go-files, which comes
// after Replace's walk has made the folders above the file.
func TestAReplaceFromWithNoSourceMakesNothing(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	write(t, dir, map[string]string{"f": "old"})
	tr, w, root := opened(t, dir)

	err := w.ReplaceFrom(root, "deep/new/f", nil)

	if !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("ReplaceFrom with a nil source = %v, want fs.ErrInvalid", err)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"f"}) {
		t.Errorf("the folder holds %v after the refusal, want only f", got)
	}
	holdsFile(t, tr, root, "f", "old")
}

// TestAReplaceFromInARootAnotherAccountOwnsIsRefused: ReplaceFrom refuses a
// root another account owns as Replace does, before it makes a folder or
// reads its source, and says whose root it is. Risk: the streaming form
// skipped the owner check the whole form makes.
func TestAReplaceFromInARootAnotherAccountOwnsIsRefused(t *testing.T) {
	t.Parallel()
	refusedIn(t, "ReplaceFrom", "sub/new/f", func(w hostfs.Writer, root model.Root, path string) error {
		return w.ReplaceFrom(root, path, strings.NewReader("new\n"))
	})
}
