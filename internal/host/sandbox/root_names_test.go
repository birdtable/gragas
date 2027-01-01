package sandbox_test

import (
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testkit "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/host/sandbox"
	"github.com/birdtable/gragas/internal/model"
)

// TestAScratchFolderIsNamedAsTheSystemNamesIt: a step starts in its scratch
// folder, so a tool names its files from that name, whatever name the cache
// folder was given by: as the system spells the temp folder, which on a
// Windows runner is a short name, and in another case where the disk folds it.
func TestAScratchFolderIsNamedAsTheSystemNamesIt(t *testing.T) {
	t.Parallel()
	top := filestest.Private(t)
	if err := os.Mkdir(filepath.Join(top, "cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	want, err := sandbox.SystemName(filepath.Join(top, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	// Private answers the folder by its long name, so it is spelled again
	// from the temp folder as the system hands that out.
	spelled := testkit.SystemTemp()
	long, err := sandbox.SystemName(spelled)
	if err != nil {
		t.Fatal(err)
	}
	below, err := filepath.Rel(long, filepath.Join(top, "cache"))
	if err != nil || !filepath.IsLocal(below) {
		t.Fatalf("%s is not below the temp folder %s: %v", top, long, err)
	}
	names := map[string]string{"as the system spells the temp folder": filepath.Join(spelled, below)}
	upper := filepath.Join(top, "CACHE")
	if there, err := os.Stat(upper); err == nil {
		here, err := os.Stat(filepath.Join(top, "cache"))
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(here, there) {
			names["in another case"] = upper
		}
	}
	at := path.Join(filepath.ToSlash(want), sandbox.Folder)
	// Before any Prepare there is no base, and a folder under the system's
	// name for it is still this adapter's to let go.
	for what, name := range names {
		gone := model.Scratch{Dir: path.Join(at, "box-0123456789abcdef"), Level: model.Isolated}
		if err := sandbox.New(sandbox.Config{Dir: name}).Release(gone); err != nil {
			t.Errorf("%s: Release with no base: %v", what, err)
		}
	}
	for what, name := range names {
		s := sandbox.New(sandbox.Config{Dir: name})
		sc, err := s.Prepare(t.Context(), model.Prepare{Level: model.Isolated})
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		t.Logf("%s: %s gives %s", what, name, sc.Dir)
		if path.Dir(sc.Dir) != at {
			t.Errorf("%s: the scratch folder is in %q, want %q", what, path.Dir(sc.Dir), at)
		}
		if err := s.Release(sc); err != nil {
			t.Errorf("%s: Release: %v", what, err)
		}
	}
}
