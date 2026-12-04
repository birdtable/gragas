package fs_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"

	"github.com/birdtable/gragas/internal/digest"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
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
	dir := t.TempDir()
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

// TestAHeldReplacePutsBytesBackUnderTheFilesModeNotTheCopys: a file with a
// mode of its own is replaced by a run, then put back as a roll-back puts it,
// from the copy the journal stores at the store's own mode, held to what the
// run wrote. The file has its bytes and the mode it had, never the copy's.
// Risk: a roll-back that restores the bytes and leaves a file more, or less,
// readable than it was.
func TestAHeldReplacePutsBytesBackUnderTheFilesModeNotTheCopys(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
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
	if err := w.Replace(root, "copies/f", []byte("old")); err != nil {
		t.Fatal(err)
	}
	trusttest.Perm(t, filepath.Join(dir, "copies", "f"), 0o644)

	err = w.Replace(root, "f", []byte("new"))
	if owner != me {
		// as TestAReplaceKeepsTheModeAndOwnerOfTheFileItReplaces holds it
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("Replace over a file %s owns, run as %s = %v, want go-files' ErrNoOwner", owner, me, err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := w.ReplaceHeld(root, "f", []byte("old"), model.Digest(digest.Prefixed([]byte("new")))); err != nil {
		t.Fatal(err)
	}

	holdsFile(t, tr, root, "f", "old")
	trusttest.Perm(t, p, 0o640)
}

// TestTheStoreMakesFilesAndFoldersShared (store.seams.3): a new file, made by
// Replace or by Append, and its new folder are shared, as this system keeps a
// file given 0644 and a folder given 0755. That they hold under a umask that
// would narrow them is go-files' write.Shared's and confine.MkdirShared's,
// which their own tests hold, and Append's own Chmod.
func TestTheStoreMakesFilesAndFoldersShared(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_, w, root := opened(t, dir)
	if err := w.Replace(root, "a/f", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := w.Append(root, "b/log", []byte("x")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"a", "b"} {
		trusttest.Perm(t, filepath.Join(dir, p), 0o755)
	}
	for _, p := range []string{"a/f", "b/log"} {
		trusttest.Perm(t, filepath.Join(dir, p), 0o644)
	}
}

// TestTheStoreTellsMissingAndUnreadableApart (store.seams.3): a missing file
// matches fs.ErrNotExist, and a folder neither that, nor fs.ErrPermission,
// nor ErrOutside, and each says which it is. A file this account may not
// read is not planted here: a mode of 0 is no denial on Windows, nor to
// root.
func TestTheStoreTellsMissingAndUnreadableApart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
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

// modeOf is the mode the system reports for path, its type bits with it, so
// a test compares a file's mode before and after a write with no number of
// its own.
func modeOf(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode()
}

// TestAnAppendKeepsTheModeOfAFileItDidNotMake: an append to a file that is
// there, given 0600, leaves its mode as it was; only a file the append's own
// open made is shared, which the control, a new file, shows.
func TestAnAppendKeepsTheModeOfAFileItDidNotMake(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, map[string]string{"private.jsonl": "{}\n"})
	p := filepath.Join(dir, "private.jsonl")
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	before := modeOf(t, p)
	_, w, root := opened(t, dir)
	for _, f := range []string{"private.jsonl", "new.jsonl"} {
		if err := w.Append(root, f, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	if got := modeOf(t, p); got != before {
		t.Errorf("after an append private.jsonl is %v, want %v as it was", got, before)
	}
	trusttest.Perm(t, filepath.Join(dir, "new.jsonl"), 0o644)
}

// TestAnAppendRacingAnotherMakerNeverWidensTheFileTheOtherMade: another
// maker makes the file at 0600 with O_CREATE|O_EXCL, in one half of the
// rounds before Append runs, and in the other in the gap between Append's
// walk, which finds no file, and its open that would make one, through the
// AppendCreating seam. Each interleaving is forced, so no round depends on
// the scheduler: the append opens the other maker's file as it is, which
// keeps the mode it was made with and holds the appended line. A file the
// append makes itself is shared, which
// TestAnAppendKeepsTheModeOfAFileItDidNotMake holds.
func TestAnAppendRacingAnotherMakerNeverWidensTheFileTheOtherMade(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		between bool
	}{
		{"made before the append", false},
		{"made between the append's walk and its open", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			_, w, root := opened(t, dir)
			for i := range 20 {
				name := fmt.Sprintf("r%d.jsonl", i)
				p := filepath.Join(dir, name)
				var made *fs.FileMode
				writer := w
				if tc.between {
					writer = hostfs.AppendCreating(w, func(string) { made = otherMakes(t, p) })
				} else {
					made = otherMakes(t, p)
				}
				if err := writer.Append(root, name, []byte("{}")); err != nil {
					t.Fatalf("round %d: %v", i, err)
				}
				if made == nil {
					t.Fatalf("round %d: Append never reached the gap before its open", i)
				}
				if got := modeOf(t, p); got != *made {
					t.Errorf("round %d: the other maker made it at %v; after the append it is %v", i, *made, got)
				}
				if b, err := os.ReadFile(p); err != nil || string(b) != "{}\n" {
					t.Errorf("round %d: the file holds %q, %v, want the appended line", i, b, err)
				}
			}
		})
	}
}

// otherMakes makes the file p at 0600 as another maker would, with
// O_CREATE|O_EXCL, and is the mode it has once made.
func otherMakes(t *testing.T, p string) *fs.FileMode {
	t.Helper()
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatalf("the other maker's open: %v", err)
	}
	info, err := f.Stat()
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatalf("the other maker's file: %v", err)
	}
	m := info.Mode()
	return &m
}
