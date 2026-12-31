package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/sandbox"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheSandboxMakesItsFoldersInTheCacheAsTheScratchKind: the Sandbox main
// wires prepares a folder in the cache folder, never in a project, at a
// name the table of kept files holds as built, of the scratch kind the cache
// command lists. Risk: a run's files written where nothing says gragas keeps
// them.
func TestTheSandboxMakesItsFoldersInTheCacheAsTheScratchKind(t *testing.T) {
	t.Parallel()
	// Prepare names its folder by the real path, and a system's temp folder may lie behind a link.
	dir, err := filepath.EvalSymlinks(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{CacheDir: dir, StateDir: filepath.Join(dir, "state"), ConfigDir: filepath.Join(dir, "config")}
	p := testWorld(t, nil, cfg)
	sc, err := p.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated, Fixtures: []model.File{{Path: "a/b.go"}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p.Sandbox.Release(sc); err != nil {
			t.Error(err)
		}
	})
	place, name, ok := cfg.Where(filepath.FromSlash(sc.Dir))
	if !ok || place != config.InCache || !strings.HasPrefix(name, sandbox.Folder+"/") {
		t.Fatalf("the folder %s is at %q, %q, %v; want in the cache's %s folder", sc.Dir, place, name, ok, sandbox.Folder)
	}
	if row, held := config.Holds(config.Persisted(), config.InCache, name); !held || !row.Built {
		t.Errorf("%s is held by %+v, %v; want a built row of the table of kept files", name, row, held)
	}
	kinds := config.CacheKinds()
	i := slices.IndexFunc(kinds, func(k config.CacheKind) bool { return k.Name == sandbox.Folder })
	if i < 0 || !kinds[i].Built || kinds[i].Place != config.InCache || !slices.Contains(kinds[i].Names, sandbox.Folder+"/*") {
		t.Errorf("no built scratch kind in the cache naming %s/*: %+v", sandbox.Folder, kinds)
	}
}

// TestCacheListAndClearReachTheWiredSandboxsNestedFolders: over the disk, the
// folders of the wired Sandbox are counted by cache list down to their files;
// the ones a stopped run left are counted by the clear plan and removed by
// cache clear, each with the lock file beside it; the one a run holds stays
// and is named in use, and one with no lock file stays; the clear ends with no
// lock held. Risk: a listing that misses the files of a run's folder, a clear
// that leaves what a stopped run left, or one that removes what a running
// check reads or a folder nothing says is unused.
func TestCacheListAndClearReachTheWiredSandboxsNestedFolders(t *testing.T) {
	t.Parallel()
	base := testenv.TempDir(t)
	cfg := config.Config{CacheDir: filepath.Join(base, "cache"), StateDir: filepath.Join(base, "state"), ConfigDir: filepath.Join(base, "config")}
	for _, d := range []string{cfg.CacheDir, cfg.StateDir, filepath.Join(base, "project")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p := testWorld(t, nil, cfg)
	// Main wires Steps after world; the clear plan counts the tools' cache folders through it.
	p.Steps = tools(cfg, 0, nil, p.Sandbox, nil)
	root := opened(t, p, filepath.Join(base, "project"))
	// A run that is still going holds the folder it prepared; the clear keeps
	// it and names it.
	held, err := p.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p.Sandbox.Release(held); err != nil {
			t.Error(err)
		}
	})
	// Two folders a stopped run left, as it leaves them: its files, and beside
	// each folder its lock file, which no process holds once the run ends.
	scratch := config.ScratchDir(cfg.CacheDir)
	var made []string
	for f, data := range map[string]string{
		"box-00000000000000aa/src/a.go": "aa", "box-00000000000000aa/src/deep/b.go": "bbb", "box-00000000000000aa.lock": "",
		"box-00000000000000bb/c.go": "c", "box-00000000000000bb.lock": "",
	} {
		at := filepath.Join(scratch, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, at, []byte(data))
		made = append(made, at)
	}
	var kinds []coreapi.CacheKind
	for _, k := range config.CacheKinds() {
		if k.Name == "scratch" {
			kinds = append(kinds, coreapi.CacheKind{Name: k.Name, Holds: k.Holds, Dir: cfg.CacheDir, Names: k.Names, Built: k.Built, Nested: k.Nested})
		}
	}
	listing, err := coreapi.CacheList(t.Context(), p, coreapi.CacheAsk{Keep: "30d", KeepSeconds: 30 * 86400, Kinds: kinds})
	if err != nil || listing.Kinds[0].Files != 6 || listing.Kinds[0].Size == nil || *listing.Kinds[0].Size != 6 {
		t.Fatalf("cache list = %+v, %v; want the scratch kind to hold 6 files of 6 bytes, the three lock files empty", listing, err)
	}
	// Names no Prepare makes, and a run's name with no lock file beside it: the
	// plan must not count what the clear leaves.
	stays := []string{filepath.Join(scratch, "mine", "sub", "f"), filepath.Join(scratch, "stray"), filepath.Join(scratch, "box-00000000000000cc", "f")}
	for _, f := range stays {
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, f, []byte("x"))
	}
	plan, err := coreapi.CacheClearPlan(t.Context(), p, root, 30*86400)
	if err != nil || plan.Scratch != 2 {
		t.Fatalf("the clear plan = %+v, %v; want 2 scratch folders", plan, err)
	}
	cleared, err := coreapi.CacheClear(t.Context(), p, root, 30*86400, nil)
	if err != nil || cleared.Word != model.Done || cleared.Scratch != plan.Scratch || !slices.Equal(cleared.InUse, []string{held.Dir}) {
		t.Fatalf("cache clear = %+v, %v; want done with the plan's %d scratch folders removed and %s in use", cleared, err, plan.Scratch, held.Dir)
	}
	for _, f := range made {
		if _, err := os.Lstat(f); !os.IsNotExist(err) {
			t.Errorf("%s is still there after a clear: %v", f, err)
		}
	}
	if _, err := os.Lstat(filepath.FromSlash(held.Dir)); err != nil {
		t.Errorf("the folder a run holds is gone after a clear: %v", err)
	}
	for _, f := range stays {
		if _, err := os.Lstat(f); err != nil {
			t.Errorf("%s, which no clear takes, is gone after a clear: %v", f, err)
		}
	}
	h, err := p.Lock.Take(t.Context(), root, model.RootLock)
	if err != nil {
		t.Fatalf("the root lock is held after a clear: %v", err)
	}
	if err := p.Lock.Release(h); err != nil {
		t.Error(err)
	}
}

// TestACacheClearInOneFolderLeavesTheScratchFolderARunInAnotherHolds: over the
// disk, two folders share the cache's one scratch folder. A run of the second
// holds its root lock as proof.Run's does and has a folder prepared; a clear
// from the first neither waits on it nor ends busy: it ends done, names that
// folder as in use and leaves it whole, and once the run releases the folder
// a clear finds nothing in use. Risk: a clear in one project that empties the
// folder a tool of another is running in, or that serialises with its run.
func TestACacheClearInOneFolderLeavesTheScratchFolderARunInAnotherHolds(t *testing.T) {
	t.Parallel()
	base := testenv.TempDir(t)
	cfg := config.Config{CacheDir: filepath.Join(base, "cache"), StateDir: filepath.Join(base, "state"), ConfigDir: filepath.Join(base, "config")}
	for _, d := range []string{cfg.CacheDir, cfg.StateDir, filepath.Join(base, "a"), filepath.Join(base, "b")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	a, b := testWorld(t, nil, cfg), testWorld(t, nil, cfg)
	// Main wires Steps after world; the clear plan counts the tools' cache folders through it.
	a.Steps, b.Steps = tools(cfg, 0, nil, a.Sandbox, nil), tools(cfg, 0, nil, b.Sandbox, nil)
	rootA := opened(t, a, filepath.Join(base, "a"))
	rootB := opened(t, b, filepath.Join(base, "b"))
	hold, err := b.Lock.Take(t.Context(), rootB, model.RootLock)
	if err != nil {
		t.Fatalf("the run of b takes its root lock: %v", err)
	}
	sc, err := b.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated, Fixtures: []model.File{{Path: "src/a.go", Data: []byte("aa")}}})
	if err != nil {
		t.Fatal(err)
	}
	// The run of b ends here whatever the test does: a lock file is open for as
	// long as its lock is held, and Windows removes no folder with a file open,
	// so a failed step before the release below left TempDir's cleanup to
	// fail on it and hide the failure. Registered after TempDir, it runs first.
	released := false
	t.Cleanup(func() {
		if !released {
			_ = b.Sandbox.Release(sc) // the folder goes with TempDir in any case
		}
		_ = b.Lock.Release(hold) // a hold already given back is refused, and nothing is left to do
	})
	cleared, err := coreapi.CacheClear(t.Context(), a, rootA, 30*86400, nil)
	if err != nil || cleared.Word != model.Done || cleared.Scratch != 0 || !slices.Equal(cleared.InUse, []string{sc.Dir}) {
		t.Fatalf("a clear from a while b's run holds its folder = %+v, %v; want done, nothing removed and %s in use", cleared, err, sc.Dir)
	}
	if got, err := os.ReadFile(filepath.Join(filepath.FromSlash(sc.Dir), "src", "a.go")); err != nil || string(got) != "aa" {
		t.Fatalf("the folder b's run holds was touched by a's clear: %q, %v", got, err)
	}
	released = true
	if err := b.Sandbox.Release(sc); err != nil {
		t.Fatal(err)
	}
	if err := b.Lock.Release(hold); err != nil {
		t.Fatal(err)
	}
	if cleared, err := coreapi.CacheClear(t.Context(), a, rootA, 30*86400, nil); err != nil || cleared.Word != model.Done || cleared.Scratch != 0 || len(cleared.InUse) != 0 {
		t.Fatalf("a clear from a once b's run released its folder = %+v, %v; want done with nothing removed or in use", cleared, err)
	}
	if left := entriesOf(t, config.ScratchDir(cfg.CacheDir)); len(left) != 0 {
		t.Errorf("the scratch folder holds %v once every run is done and cleared, want nothing", left)
	}
}

// entriesOf is the names in dir.
func entriesOf(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}
