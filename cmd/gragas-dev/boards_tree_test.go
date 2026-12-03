package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
)

// TestTheBoardsDiffListsWhatIsInOneTreeAloneAndWhatDiffers holds diffTrees, now read through
// host/fs's Tree.List: a file in one folder alone, on either side and in a subfolder, and a file
// whose bytes differ are each one line, and a file the same in both is none.
// Risk: a listing that drops a subfolder's files, or names them by another path than the walk did.
func TestTheBoardsDiffListsWhatIsInOneTreeAloneAndWhatDiffers(t *testing.T) {
	t.Parallel()
	have, want := t.TempDir(), t.TempDir()
	put(t, have, "same.html", "same")
	put(t, want, "same.html", "same")
	put(t, have, "sub/differs.json", "one")
	put(t, want, "sub/differs.json", "two")
	put(t, have, "sub/deep/have.html", "h")
	put(t, want, "want.html", "w")
	got, err := diffTrees(have, want)
	if err != nil {
		t.Fatal(err)
	}
	wantLines := []string{
		"Only in " + have + ": sub/deep/have.html",
		"Files " + filepath.Join(have, "sub/differs.json") + " and " + filepath.Join(want, "sub/differs.json") + " differ",
		"Only in " + want + ": want.html",
	}
	if !slices.Equal(got, wantLines) {
		t.Errorf("diffTrees:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantLines, "\n"))
	}
}

// TestTheBoardsDiffReadsAMissingFolderAsEmpty: a folder that is not there holds nothing, so
// every file of the other side is in it alone, and no error is answered.
// Risk: a missing canvas/ that fails the check with an error in place of naming each file.
func TestTheBoardsDiffReadsAMissingFolderAsEmpty(t *testing.T) {
	t.Parallel()
	want := t.TempDir()
	put(t, want, "a.html", "a")
	missing := filepath.Join(t.TempDir(), "not-there")
	got, err := diffTrees(missing, want)
	if err != nil {
		t.Fatalf("a missing folder: %v; want it read as empty", err)
	}
	if w := []string{"Only in " + want + ": a.html"}; !slices.Equal(got, w) {
		t.Errorf("a missing folder: %q, want %q", got, w)
	}
}

// TestTheBoardsDiffRefusesALinkInATree: a link below a tree is refused by its path, never read
// through, so a board is compared by the bytes the tree holds and not by what a link leads to.
// Risk: a walk that follows a link out of canvas/ and compares a file outside the tree.
func TestTheBoardsDiffRefusesALinkInATree(t *testing.T) {
	t.Parallel()
	have, want := t.TempDir(), t.TempDir()
	outside := t.TempDir()
	put(t, outside, "a.html", "a")
	put(t, want, "out/a.html", "a")
	root, err := os.OpenRoot(have)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	if err := confine.LinkFolder(root, outside, "out"); err != nil {
		t.Fatal(err)
	}
	got, err := diffTrees(have, want)
	if err == nil || !strings.Contains(err.Error(), "out is not a regular file") {
		t.Errorf("a link in the tree: %q, %v; want it refused by its path", got, err)
	}
}
