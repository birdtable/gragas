package fs_test

import (
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/model"
)

// TestATreeLetsGoOfAFolderAndOfThoseBelowIt: LetGo of a folder drops it and
// each opened folder below it, and no other, so a folder made again at the
// same path is read as the new one. A folder never opened, one that is gone and
// a second LetGo are nil. Planted failure: a LetGo that drops nothing, after
// which the new folder's file is not there; or one that matches by the bare
// prefix, after which the sibling reads no more.
func TestATreeLetsGoOfAFolderAndOfThoseBelowIt(t *testing.T) {
	t.Parallel()
	base := testenv.TempDir(t)
	tree := newTree(t)
	open := func(name, data string) model.Root {
		t.Helper()
		dir := filepath.Join(base, filepath.FromSlash(name))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		root, err := tree.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return root
	}
	reads := func(root model.Root, want string) {
		t.Helper()
		if got, err := tree.Read(root, "a.txt"); err != nil || string(got) != want {
			t.Errorf("Read in %s = %q, %v; want %q", root, got, err, want)
		}
	}
	open("one", "old")
	open("one/in", "old")
	sibling := open("one-more", "kept")

	one := filepath.Join(base, "one")
	if err := tree.LetGo(one); err != nil {
		t.Fatalf("LetGo = %v; want nil", err)
	}
	if err := os.Rename(one, filepath.Join(base, "gone")); err != nil {
		t.Fatal(err)
	}
	if err := tree.LetGo(one); err != nil {
		t.Errorf("LetGo of a folder that is gone = %v; want nil", err)
	}
	reads(open("one", "new"), "new")
	reads(open("one/in", "new"), "new")
	reads(sibling, "kept")
	if err := tree.LetGo(filepath.Join(base, "gone")); err != nil {
		t.Errorf("LetGo of a folder never opened = %v; want nil", err)
	}
}
