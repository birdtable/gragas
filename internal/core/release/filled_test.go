package release_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const installed = "/project/node_modules/@example/rules"

// fills is the part of the releases cache that holds filled copies, in w.
type fills struct {
	w *porttest.World
	// put counts the files handed over.
	put int
}

func (f *fills) at(hash string) string { return cache + "/filled/" + strings.TrimPrefix(hash, "t2:") }

func (f *fills) Filled(_ context.Context, hash string) (model.Root, error) {
	if _, ok := f.w.File(model.Root(f.at(hash)), release.RulebookTable); !ok {
		return "", port.ErrNotFetched
	}
	return model.Root(f.at(hash)), nil
}

func (f *fills) Fill(_ context.Context, hash string, files func(func(string, []byte) error) error) (model.Root, error) {
	got := map[string]string{}
	if err := files(func(at string, data []byte) error {
		f.put++
		got[at] = string(data)
		return nil
	}); err != nil {
		return "", err
	}
	if porttest.TreeSum(got) != hash {
		return "", errors.New("other files")
	}
	f.w.Seed(f.at(hash), got)
	return model.Root(f.at(hash)), nil
}

// readTree is a Tree whose List and ReadWithin a test can change.
type readTree struct {
	port.Tree
	list func([]model.Entry) []model.Entry
	read func(at string) error
}

func (r readTree) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	entries, err := r.Tree.List(root, dir, scope)
	if err != nil || r.list == nil || string(root) != installed {
		return entries, err
	}
	return r.list(entries), nil
}

func (r readTree) ReadWithin(root model.Root, at string, most int64, names port.Names) ([]byte, error) {
	if r.read != nil && string(root) == installed {
		if err := r.read(at); err != nil {
			return nil, err
		}
	}
	return r.Tree.ReadWithin(root, at, most, names)
}

// packageWorld is a world with an empty releases cache and files as the
// installed package, and what fills the one from the other.
func packageWorld(t *testing.T, files map[string]string) (*porttest.World, *fills, release.Fills) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(cache, nil)
	w.Seed(installed, files)
	f := &fills{w: w}
	p := w.Ports()
	return w, f, release.Fills{Filler: f, Remote: p.Remote, Tree: p.Tree, Cache: cache}
}

func wantOf(hash string) release.Want {
	return release.Want{Source: source, Version: version, ContentHash: hash, Field: field, Commit: strings.Repeat("c", 40)}
}

// TestAnInstalledPackageFillsTheCacheAndIsReadThere: the release is copied
// whole, less what a package manager and git keep at its root, and is then
// answered from the cache with the lock's commit, whatever becomes of the
// package.
func TestAnInstalledPackageFillsTheCacheAndIsReadThere(t *testing.T) {
	t.Parallel()
	tree := releaseFiles()
	tree["pairs/node_modules/dep/index.js"] = "1\n"
	hash := fingerprintOf(tree)
	files := maps.Clone(tree)
	files["node_modules/dep/index.js"] = "dep\n"
	files[".git/config"] = "x\n"
	w, _, from := packageWorld(t, files)
	if _, err := from.Held(t.Context(), wantOf(hash)); !errors.Is(err, port.ErrNotFetched) {
		t.Fatalf("Held before a copy = %v; want port.ErrNotFetched", err)
	}
	got, err := from.From(t.Context(), installed, wantOf(hash))
	if err != nil {
		t.Fatalf("From: %v", err)
	}
	if got.Hash != hash || got.Commit != strings.Repeat("c", 40) || got.Moved != nil || len(got.List.Files) != len(tree) {
		t.Errorf("From = %+v; want the release by its hash, with the lock's commit and nothing moved", got)
	}
	w.RemoveRoot(installed)
	again, err := from.Held(t.Context(), wantOf(hash))
	if err != nil || again.Root != got.Root {
		t.Errorf("Held with the package gone = %+v, %v; want the copy at %s", again, err, got.Root)
	}
}

// TestAFilledCopyChangedInTheCacheIsRefused: the copy is walked on every
// read, and one that changed is refused and left as it is.
func TestAFilledCopyChangedInTheCacheIsRefused(t *testing.T) {
	t.Parallel()
	hash := fingerprintOf(releaseFiles())
	w, f, from := packageWorld(t, releaseFiles())
	if _, err := from.From(t.Context(), installed, wantOf(hash)); err != nil {
		t.Fatal(err)
	}
	changed := releaseFiles()
	changed["rulebook.yaml"] = "rulebook: changed\n"
	w.Seed(f.at(hash), changed)
	_, err := from.Held(t.Context(), wantOf(hash))
	refusedAs(t, err, release.HashMismatch, hash)
	if got, _ := w.File(model.Root(f.at(hash)), "rulebook.yaml"); got != changed["rulebook.yaml"] {
		t.Errorf("rulebook.yaml is %q after Held; want it left as it was", got)
	}
}

// TestAFilledCopyIsNeverMetWithoutAHash: a pin with no hash finds no filled
// copy and fills none.
func TestAFilledCopyIsNeverMetWithoutAHash(t *testing.T) {
	t.Parallel()
	_, f, from := packageWorld(t, releaseFiles())
	_, err := from.Held(t.Context(), wantOf(""))
	refusedAs(t, err, release.HashEmpty)
	_, err = from.From(t.Context(), installed, wantOf(""))
	refusedAs(t, err, release.HashEmpty)
	if f.put != 0 {
		t.Errorf("%d files were handed over; want none", f.put)
	}
}

// TestAPackageThatIsNotAReleaseIsNotTaken: a row no release may have ends the
// copy before the first file is handed over, and a file that is not there any
// more, or is a link by now, ends it where it is.
func TestAPackageThatIsNotAReleaseIsNotTaken(t *testing.T) {
	t.Parallel()
	add := func(e model.Entry) func([]model.Entry) []model.Entry {
		return func(in []model.Entry) []model.Entry { return append(in, e) }
	}
	failing := func(err error) func(string) error {
		return func(at string) error {
			if at == "rulebook.yaml" {
				return err
			}
			return nil
		}
	}
	failed := errors.New("the disk failed")
	for _, c := range []struct {
		name  string
		tree  readTree
		cause release.Cause
		is    error
		judge bool
	}{
		{name: "a link, a pipe or a device", tree: readTree{list: add(model.Entry{Path: "z", Special: true})}, cause: release.FileNotPlain, judge: true},
		{name: "a file over the bound", tree: readTree{list: add(model.Entry{Path: "z", Size: release.MaxFile + 1})}, cause: release.FileNotPlain, judge: true},
		{name: "too many rows", tree: readTree{list: func(in []model.Entry) []model.Entry {
			return append(in, make([]model.Entry, release.MaxEntries)...)
		}}, cause: release.FileNotPlain, judge: true},
		{name: "a file gone since", tree: readTree{read: failing(port.ErrOutside)}, cause: release.FileChanged},
		{name: "a file that is a link by now", tree: readTree{read: failing(port.ErrLinked)}, cause: release.FileChanged},
		{name: "a file that cannot be read", tree: readTree{read: failing(failed)}, is: failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			hash := fingerprintOf(releaseFiles())
			_, f, from := packageWorld(t, releaseFiles())
			c.tree.Tree = from.Tree
			from.Tree = c.tree
			_, err := from.From(t.Context(), installed, wantOf(hash))
			if c.is != nil {
				if !errors.Is(err, c.is) {
					t.Errorf("From = %v; want %v", err, c.is)
				}
			} else {
				refusedAs(t, err, c.cause)
			}
			if c.judge && f.put != 0 {
				t.Errorf("%d files were handed over first; want none", f.put)
			}
			if _, err := from.Held(t.Context(), wantOf(hash)); !errors.Is(err, port.ErrNotFetched) {
				t.Errorf("Held after it = %v; want port.ErrNotFetched", err)
			}
		})
	}
}
