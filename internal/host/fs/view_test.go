package fs_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"

	"github.com/birdtable/gragas/internal/model"
)

// seen is what a walk of a view finds at one path: a folder, a file's
// content, or that the read was refused.
type seen struct {
	dir     bool
	content string
	refused bool
}

// walkAll walks fsys from its root and reads every file it lists.
func walkAll(t *testing.T, fsys fs.FS) map[string]seen {
	t.Helper()
	got := map[string]seen{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			got[p] = seen{dir: true}
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		got[p] = seen{content: string(data), refused: err != nil}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return got
}

// TestTheViewReadsWhatTheOldRepoReads: audit reads a
// repository through Tree.FS as it reads one through the old Repo today, on
// one tree that holds a tool's config, a nested folder, a link inside the
// root to a file and to a folder, and a link that leads out. Each path is
// listed by both, and each file reads the same bytes or is refused by both:
// the links, inside and out, are refused, the files behind
// them read by their own paths. Planted failure: FS back on os.Root's bare
// FS(), which follows the link inside, and the file behind it reads.
func TestTheViewReadsWhatTheOldRepoReads(t *testing.T) {
	t.Parallel()
	testenv.Links(t)
	base := testenv.TempDir(t)
	dir := filepath.Join(base, "repo")
	write(t, dir, map[string]string{
		".golangci.yml":       "version: \"2\"\n",
		"rulebook/parts.yaml": "part: base\n",
		"rulebook/deep/a.md":  "a\n",
		"empty":               "",
	})
	write(t, filepath.Join(base, "beyond"), map[string]string{"secret": "outside\n"})
	plant(t, dir, map[string]string{
		"linked.yml": ".golangci.yml",
		"book":       "rulebook",
		"out":        "../beyond",
	})
	// asked before the old Repo's Close is registered, so the look comes after it
	tr := newTree(t)
	old, err := hostfs.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = old.Close() })
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatalf("Tree.Open: %v", err)
	}
	view, err := tr.FS(root)
	if err != nil {
		t.Fatalf("FS: %v", err)
	}
	want, got := walkAll(t, old), walkAll(t, view)
	for p, w := range want {
		if g, ok := got[p]; !ok || g != w {
			t.Errorf("%s: the view sees %+v (listed %v), the old Repo %+v", p, g, ok, w)
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			t.Errorf("%s: the view lists it, the old Repo does not", p)
		}
	}
	for _, p := range []string{"linked.yml", "book", "out"} {
		if w := want[p]; !w.refused {
			t.Errorf("%s: the old Repo read it through the link as %+v, so the two agree on no refusal", p, w)
		}
	}
	for _, p := range []string{"book/parts.yaml", "out/secret"} {
		if data, err := fs.ReadFile(view, p); err == nil {
			t.Errorf("ReadFile(%s) in the view = %q through a link, want refused", p, data)
		}
	}
	if w := want["rulebook/parts.yaml"]; w.refused || w.content != "part: base\n" {
		t.Errorf("the control: rulebook/parts.yaml is %+v, want it read", w)
	}
}

// TestAViewOrAnOpenInOfARootNotOpenedIsAnError: a root this tree never
// opened has no view and nothing opens in it; an empty view would read as a
// repository with no file. The control: the same calls on a root it opened.
func TestAViewOrAnOpenInOfARootNotOpenedIsAnError(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testenv.TempDir(t), "root")
	write(t, dir, map[string]string{"rules/a.yaml": "a: 1\n"})
	tr := newTree(t)
	never := model.Root(filepath.ToSlash(dir))
	if v, err := tr.FS(never); err == nil {
		t.Errorf("FS of a root never opened = %v, nil; want an error", v)
	}
	if got, err := tr.OpenIn(never, "rules"); err == nil {
		t.Errorf("OpenIn in a root never opened = %q, nil; want an error", got)
	}
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := tr.FS(root); err != nil {
		t.Errorf("the control: FS = %v", err)
	}
	if _, err := tr.OpenIn(root, "rules"); err != nil {
		t.Errorf("the control: OpenIn(rules) = %v", err)
	}
}

// TestAViewOfARootWhoseFolderIsGoneIsAnError: a root whose folder was
// removed after it was opened has no view, never an empty one. A system
// that refuses to remove a folder held open leaves it there, and the view
// then still reads it: either way the view never answers a folder that is
// not the one opened. RemoveAll empties a folder before it removes it, so the
// kept folder may already have lost its file: the view then says the file is
// not there, and never reads other bytes. Planted failure: FS without its
// check of the folder at the root's name, which answers an empty view of the
// removed folder.
func TestAViewOfARootWhoseFolderIsGoneIsAnError(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testenv.TempDir(t), "root")
	write(t, dir, map[string]string{"a.yaml": "a: 1\n"})
	tr := newTree(t)
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		view, err := tr.FS(root)
		if err != nil {
			t.Fatalf("FS of a folder the system kept = %v", err)
		}
		if data, err := fs.ReadFile(view, "a.yaml"); err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && string(data) != "a: 1\n" {
			t.Errorf("ReadFile(a.yaml) of a folder the system kept = %q, %v", data, err)
		}
		return
	}
	view, err := tr.FS(root)
	if err == nil {
		t.Errorf("FS of a root whose folder is gone = %v, nil; want an error", view)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("FS of a root whose folder is gone = %v, want fs.ErrNotExist", err)
	}
}

// TestAListOfARootWhoseFolderWasReplacedIsAnError: with another folder at the
// root's name, neither the root nor a folder below it is an empty list, and
// nothing of the new folder is listed. A system that refuses to remove a
// folder held open leaves the root there, empty, and then each is an empty
// list. The control: the new folder, opened by a tree of its own, lists its
// file. Planted failure: stands without its SameFile, which finds a folder at
// the name and answers an empty list.
func TestAListOfARootWhoseFolderWasReplacedIsAnError(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testenv.TempDir(t), "root")
	write(t, dir, map[string]string{"rules/a.yaml": "a: 1\n"})
	tr := newTree(t)
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	kept := os.RemoveAll(dir) != nil
	if !kept {
		write(t, dir, map[string]string{"rules/b.yaml": "b: 1\n"})
	}
	for _, below := range []string{"", "rules", "no-such"} {
		got, err := tr.List(root, below, model.Every)
		if kept {
			if err != nil || len(got) != 0 {
				t.Errorf("List(%q) of a root the system kept = %v, %v, want an empty list", below, got, err)
			}
			continue
		}
		e, ok := errors.AsType[*fs.PathError](err)
		if !ok || e.Path != "." || errors.Is(err, fs.ErrNotExist) || got != nil {
			t.Errorf("List(%q) of a replaced root = %v, %v, want a *fs.PathError of . that is no fs.ErrNotExist", below, got, err)
		}
	}
	if kept {
		return
	}
	other := newTree(t)
	again, err := other.Open(dir)
	if err != nil {
		t.Fatalf("the control: Open = %v", err)
	}
	if got, err := other.List(again, "rules", model.Every); err != nil || len(got) != 1 || got[0].Path != "rules/b.yaml" {
		t.Errorf("the control: List(rules) = %v, %v, want rules/b.yaml", got, err)
	}
}

// TestAnEmptyListOfARootThatCannotBeLookedAtIsAnError: where the folder above
// the root is closed to this account, whether the root still stands cannot be
// said, so a list with nothing in it is that error and never empty. A list
// with entries in it takes no such look, and is answered. Planted failure:
// nothingIn that answers an empty list for any error but a root gone or
// replaced.
func TestAnEmptyListOfARootThatCannotBeLookedAtIsAnError(t *testing.T) {
	t.Parallel()
	if !testenv.KeepsModes(t) {
		return
	}
	above := filepath.Join(testenv.TempDir(t), "above")
	dir := filepath.Join(above, "root")
	write(t, dir, map[string]string{"rules/a.yaml": "a: 1\n"})
	tr := newTree(t)
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := os.Chmod(above, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(above, 0o700); err != nil {
			t.Error(err)
		}
	})
	if got, err := tr.List(root, "no-such", model.Every); !errors.Is(err, fs.ErrPermission) || got != nil {
		t.Errorf("List(no-such) = %v, %v, want no list and fs.ErrPermission", got, err)
	}
	if got, err := tr.List(root, "rules", model.Every); err != nil || len(got) != 1 {
		t.Errorf("the control: List(rules) = %v, %v, want its one file", got, err)
	}
}

// TestAnEmptyListOfARootMovedAwayIsAnError: a root moved from its name is read
// whole through its handle, and a folder in it with nothing in it is listed
// with no error of the system: the look at the root's name alone tells it is
// gone. A list with entries takes no such look, and is answered. A system that
// refuses to move a folder held open leaves the root there, and the list is
// empty. Planted failure: List that answers a walk that found nothing without
// that look.
func TestAnEmptyListOfARootMovedAwayIsAnError(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testenv.TempDir(t), "root")
	if err := os.MkdirAll(filepath.Join(dir, "empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	tr := newTree(t)
	root, err := tr.Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	kept := os.Rename(dir, dir+".aside") != nil
	got, err := tr.List(root, "empty", model.Every)
	if e, ok := errors.AsType[*fs.PathError](err); !kept && (!ok || e.Path != "." || errors.Is(err, fs.ErrNotExist) || got != nil) {
		t.Errorf("List(empty) of a root moved away = %v, %v, want a *fs.PathError of . that is no fs.ErrNotExist", got, err)
	}
	if kept && (err != nil || len(got) != 0) {
		t.Errorf("List(empty) of a root the system kept = %v, %v, want an empty list", got, err)
	}
	if got, err := tr.List(root, "", model.Every); err != nil || len(got) != 1 || got[0].Path != "empty" {
		t.Errorf("the control: List = %v, %v, want the folder empty", got, err)
	}
}

// TestAViewOfAnOpenInRootWhoseFolderIsGoneOrReplacedIsAnError: a root OpenIn
// made is held to the folder at its own name as one Open made is. With that
// folder moved away it has no view and the error is fs.ErrNotExist; with
// another folder at its name it has no view either, and the error is not that
// one. A system that refuses to move a folder held open keeps the folder
// there, nothing is put in its place, and the root still has its view. The
// control: before the move the root has a view, and after it the root it was
// opened in still has one. Planted failure: FS without its check of the folder
// at the root's name.
func TestAViewOfAnOpenInRootWhoseFolderIsGoneOrReplacedIsAnError(t *testing.T) {
	t.Parallel()
	for name, replaced := range map[string]bool{"gone": false, "replaced": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(testenv.TempDir(t), "root")
			write(t, dir, map[string]string{"rules/a.yaml": "a: 1\n"})
			tr := newTree(t)
			root, err := tr.Open(dir)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			sub, err := tr.OpenIn(root, "rules")
			if err != nil {
				t.Fatalf("OpenIn(rules): %v", err)
			}
			if _, err := tr.FS(sub); err != nil {
				t.Fatalf("the control: FS before the move = %v", err)
			}
			below := filepath.Join(dir, "rules")
			kept := os.Rename(below, below+".aside") != nil
			if replaced && !kept {
				write(t, dir, map[string]string{"rules/b.yaml": "b: 1\n"})
			}
			view, err := tr.FS(sub)
			if !kept && (err == nil || view != nil || errors.Is(err, fs.ErrNotExist) == replaced) {
				t.Errorf("FS = %v, %v, want no view, and fs.ErrNotExist only for a folder that is gone", view, err)
			}
			if kept && (err != nil || view == nil) {
				t.Errorf("FS of a folder the system kept = %v, %v, want its view", view, err)
			}
			if _, err := tr.FS(root); err != nil {
				t.Errorf("the control: FS of the root it was opened in = %v", err)
			}
		})
	}
}
