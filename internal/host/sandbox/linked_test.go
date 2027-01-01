package sandbox_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/host/sandbox"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestACacheFolderThroughALinkGivesTheScratchFolderByItsRealPath: with the
// cache folder reached through a link of this account's own, as a linked
// ~/.cache is, Prepare answers the scratch folder by the path with no link in
// it, the start check is run in that same path, and another adapter of the
// same setting, as a later gragas is, counts, names in use and releases it.
// go-proc's block takes a read-write folder by its real path alone.
// Risk: a sandboxed step that is not run on a machine whose cache folder, or
// a folder above it, is a link, or a scratch folder no Release takes back.
func TestACacheFolderThroughALinkGivesTheScratchFolderByItsRealPath(t *testing.T) {
	t.Parallel()
	real, link := cache(t), filepath.Join(filestest.Private(t), "link")
	testenv.Link(t, real, link)
	checked := ""
	cfg := sandbox.Config{Dir: link, Block: true, Gives: linuxBlock,
		StartCheck: func(_ context.Context, dir string) error { checked = dir; return nil }}
	s := sandbox.New(cfg)
	sc, err := s.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.FromSlash(sc.Dir)
	if want := filepath.Join(real, sandbox.Folder); filepath.Dir(dir) != want {
		t.Errorf("the scratch folder = %s, want one in %s", dir, want)
	}
	if checked != dir {
		t.Errorf("the start check ran in %s, want the scratch folder %s", checked, dir)
	}
	later := sandbox.New(cfg)
	if n, inUse, err := later.Sweep(); n != 0 || len(inUse) != 1 || err != nil {
		t.Errorf("a sweep beside the run = %d, %q, %v; want none removed and the one in use", n, inUse, err)
	}
	if err := s.Release(sc); err != nil {
		t.Errorf("Release = %v", err)
	}
	if left := runs(t, real); len(left) != 0 {
		t.Errorf("left after Release: %q", left)
	}
	if err := later.Release(sc); err != nil {
		t.Errorf("Release again, by another adapter = %v, want nothing to do", err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Errorf("the link to the cache folder: %v, want it left", err)
	}
}

// TestReleaseOnceTheScratchFoldersAreGoneHasNothingToDo: the scratch folders'
// base is gone when a run ends, as when a person cleared the cache under it.
// Release of a folder made there has nothing to do and says so, with the cache
// folder named plainly and through a link, with the base alone gone and with
// the cache folder's real folder gone too, while a folder of another place is
// refused still. The run's lock is dropped before the clearing: a held file
// cannot be removed on every system. Held is the run whose folder the adapter
// still holds, with the cache folder named in another case: once that folder
// is gone whole, nothing says how it was spelled.
// Risk: a run that ends in an error for a folder that is no longer there, or
// a folder this adapter never made taken as released.
// Planted: Release comparing with the setting's own path once the base is gone
// (both linked rows red), not comparing at all (the folder of another place
// red in every row), and asking the system the name of a folder the adapter
// answered (the held row with the cache folder gone red, where names are one
// in either case).
func TestReleaseOnceTheScratchFoldersAreGoneHasNothingToDo(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"plain", "linked", "held"} {
		for _, whole := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, the cache folder gone %v", how, whole), func(t *testing.T) {
				t.Parallel()
				real := filepath.Join(cache(t), "real")
				if err := os.Mkdir(real, 0o700); err != nil {
					t.Fatal(err)
				}
				dir := real
				switch how {
				case "linked":
					dir = filepath.Join(filestest.Private(t), "link")
					testenv.Link(t, real, dir)
				case "held":
					// where case tells two names apart, the plain name is the one there is
					upper := filepath.Join(filepath.Dir(real), "REAL")
					if _, err := os.Stat(upper); err == nil {
						dir = upper
					}
				}
				s := sandbox.New(sandbox.Config{Dir: dir})
				sc, err := s.Prepare(t.Context(), model.Prepare{Level: model.Isolated})
				if err != nil {
					t.Fatal(err)
				}
				if how != "held" {
					if err := sandbox.Abandon(s, sc); err != nil {
						t.Fatal(err)
					}
				}
				gone := filepath.Join(real, sandbox.Folder)
				if whole {
					gone = real
				}
				// a system that holds the file of an open lock clears nothing under a run
				if err := os.RemoveAll(gone); err != nil && how != "held" {
					t.Fatal(err)
				}
				if err := s.Release(sc); err != nil {
					t.Errorf("Release = %v, want nothing to do", err)
				}
				other := model.Scratch{Dir: filepath.ToSlash(filepath.Join(cache(t), sandbox.Folder, filepath.Base(sc.Dir)))}
				if err := s.Release(other); !errors.Is(err, port.ErrRefused) {
					t.Errorf("Release of a folder of another place = %v, want refused", err)
				}
			})
		}
	}
}

// TestReleaseIsRefusedWhereTheCacheFolderDoesNotResolve: the scratch folders'
// base is gone and the cache folder is a link whose text goes up from a folder
// that is not there. Where the system finds no place at such a link, Release
// is refused with the reason, since the folder it is given cannot be compared
// with the base. A system that takes the text by its spelling finds the place,
// and Release has nothing to do there.
// Risk: a folder taken as released that was compared with nothing.
func TestReleaseIsRefusedWhereTheCacheFolderDoesNotResolve(t *testing.T) {
	t.Parallel()
	top := cache(t)
	real, link := filepath.Join(top, "real"), filepath.Join(top, "link")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, real, link)
	s := sandbox.New(sandbox.Config{Dir: link})
	sc, err := s.Prepare(t.Context(), model.Prepare{Level: model.Isolated})
	if err != nil {
		t.Fatal(err)
	}
	if err := sandbox.Abandon(s, sc); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.RemoveAll(filepath.Join(real, sandbox.Folder)), os.Remove(link)); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, filepath.FromSlash("gone/../real"), link)
	_, unresolved := os.Stat(link)
	err = s.Release(sc)
	switch {
	case unresolved == nil && err != nil:
		t.Errorf("Release = %v, want nothing to do where the cache folder resolves", err)
	case unresolved != nil && (!errors.Is(err, port.ErrRefused) || !errors.Is(err, fs.ErrNotExist)):
		t.Errorf("Release = %v, want refused with the reason, %v", err, unresolved)
	}
	t.Logf("the cache folder resolves: %v", unresolved == nil)
}
