package fs_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/port"
)

// The modes below are read through go-files' trusttest.Perm, which holds a
// path to the mode this system keeps for a mode os.Chmod is given: the mode
// itself on Unix, the read-only attribute's reading of it on Windows, and a
// private one private to this account by its access list as well.

// TestAReplaceKeepsTheModeAndOwnerOfTheFileItReplaces (cli.commands.23): the
// old file's mode and owner, as trust.OwnerOf reads it, are the new
// file's. Where this account does not own the old file, as on Windows under
// an elevated token that makes files the Administrators', go-files keeps no
// owner but the writer's, so the replace is refused with go-files'
// write.ErrNoOwner, names why, and leaves the file as it was. That a group is
// kept is go-files' KeepOwner's, which its own tests hold.
func TestAReplaceKeepsTheModeAndOwnerOfTheFileItReplaces(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	write(t, dir, map[string]string{"f": "old"})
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

	err = w.Replace(root, "f", []byte("new"))

	if owner != me {
		if !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), "another account's") {
			t.Errorf("Replace over a file %s owns, run as %s = %v, want go-files' ErrNoOwner (errors.ErrUnsupported), said", owner, me, err)
		}
		holdsFile(t, tr, root, "f", "old")
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if by := ownerOf(t, p); by != owner {
		t.Errorf("the new file's owner is %s; want %s", by, owner)
	}
	trusttest.Perm(t, p, 0o640)
}

// TestTheStoreMakesFilesAndFoldersShared (store.seams.3): a new file, made by
// Replace, and its new folder are shared, as this system keeps a
// file given 0644 and a folder given 0755. That they hold under a umask that
// would narrow them is go-files' write.Shared's and confine.MkdirShared's,
// which their own tests hold.
func TestTheStoreMakesFilesAndFoldersShared(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	_, w, root := opened(t, dir)
	if err := w.Replace(root, "a/f", []byte("x")); err != nil {
		t.Fatal(err)
	}
	trusttest.Perm(t, filepath.Join(dir, "a"), 0o755)
	trusttest.Perm(t, filepath.Join(dir, "a", "f"), 0o644)
}

// TestTheStoreTellsMissingAndUnreadableApart (store.seams.3): a missing file
// matches fs.ErrNotExist, and a folder neither that, nor fs.ErrPermission,
// nor ErrOutside, and each says which it is. A file this account may not
// read is not planted here: a mode of 0 is no denial on Windows, nor to
// root.
func TestTheStoreTellsMissingAndUnreadableApart(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	write(t, dir, map[string]string{"folder/a": "a"})
	tr, _, root := opened(t, dir)
	_, missing := tr.Read(root, "none")
	_, unreadable := tr.Read(root, "folder")
	if !errors.Is(missing, fs.ErrNotExist) || errors.Is(missing, fs.ErrPermission) || !strings.Contains(missing.Error(), "missing") {
		t.Errorf("a missing file: %v", missing)
	}
	if unreadable == nil || errors.Is(unreadable, fs.ErrNotExist) || errors.Is(unreadable, fs.ErrPermission) ||
		errors.Is(unreadable, port.ErrOutside) || !strings.Contains(unreadable.Error(), "cannot be read") {
		t.Errorf("a folder read as a file: %v", unreadable)
	}
}
