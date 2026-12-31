package git_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port/contracttest"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// smallBound is the bound the rows below plant: a release with a few bytes of
// rules is far within it, and one with incompressible bytes past it.
const smallBound = 64 << 10

// grown adds v2 to a source that holds v1: a release past smallBound.
func grown(t *testing.T) remoteWorld {
	t.Helper()
	w := newRemote(t, contracttest.TheRelease())
	b := make([]byte, 4*smallBound)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	files := releaseWith("two\n")
	files["presets/big"] = string(b)
	files[contracttest.TipList] = "withdrawn: []\n"
	commitAll(t, w.home, w.src, files, "two")
	story(t, w.home, w.src, "tag", "v2.0.0")
	return w
}

// pastBound holds err to the refusal of a fetch that wrote too much.
func pastBound(t *testing.T, err error) {
	t.Helper()
	r, ok := errors.AsType[*git.Refused](err)
	if !ok || !strings.Contains(err.Error(), "the most a fetch may write") {
		t.Fatalf("err = %v; want the refusal of a fetch past the bound", err)
	}
	if strings.Contains(r.Hint(), "again") {
		t.Errorf("the next step is %q; want none that runs it again", r.Hint())
	}
}

// cached is every file below the releases cache but the locks.
func cached(t *testing.T, rels string) []string {
	t.Helper()
	var out []string
	for _, e := range repotest.ListOrNone(t, rels, "") {
		if !e.Dir && !strings.HasSuffix(e.Path, ".lock") {
			out = append(out, filepath.Join(rels, filepath.FromSlash(e.Path)))
		}
	}
	slices.Sort(out)
	return out
}

// TestAReleasePastTheBoundIsRefusedTwiceAndLeavesTheCacheAsItWas: a release
// whose fetch writes past the bound is refused, changes no file of the cache,
// and the next run is refused as the first was.
func TestAReleasePastTheBoundIsRefusedTwiceAndLeavesTheCacheAsItWas(t *testing.T) {
	t.Parallel()
	w := grown(t)
	g := git.WithBound(w.adapter(t), smallBound)
	if _, err := g.Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Fatal(err)
	}
	before := cached(t, w.rels)
	for range 2 {
		_, err := g.Fetch(t.Context(), w.src, "v2.0.0")
		pastBound(t, err)
		if after := cached(t, w.rels); !slices.Equal(before, after) {
			t.Fatalf("the cache held %q, then %q; want the same", before, after)
		}
	}
}

// boundary: maxArchive
// TestAReleaseWhoseTarIsPast64MiBIsFetched: a release of five files of 13 MiB,
// whose tar is past 64 MiB, is fetched whole. Planted failure: maxArchive at
// 64 MiB.
func TestAReleaseWhoseTarIsPast64MiBIsFetched(t *testing.T) {
	t.Parallel()
	w := newRemote(t, contracttest.TheRelease())
	const each = 13 << 20
	files := releaseWith("two\n")
	for i := range 5 {
		files["presets/big"+strconv.Itoa(i)] = strings.Repeat(strconv.Itoa(i), each)
	}
	commitAll(t, w.home, w.src, files, "two")
	story(t, w.home, w.src, "tag", "v2.0.0")
	got, err := w.adapter(t).Fetch(t.Context(), w.src, "v2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(string(got), "presets", "big4"))
	if err != nil || info.Size() != each {
		t.Errorf("the last file of the release: %v, %v; want %d bytes", info, err, each)
	}
}

// TestATagsMessagePastTheBoundIsRefused: the fetch of a tag's message is held
// to the same bound.
func TestATagsMessagePastTheBoundIsRefused(t *testing.T) {
	t.Parallel()
	w := grown(t)
	_, err := git.WithBound(w.adapter(t), smallBound).Tag(t.Context(), w.src, "2.0.0")
	pastBound(t, err)
}

// TestATipPastTheBoundIsNotAnsweredFromTheKeptTip: the fetch of the tip is
// held to the bound, and past it the tip the cache kept is not the answer.
func TestATipPastTheBoundIsNotAnsweredFromTheKeptTip(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{contracttest.TipList: "withdrawn: []\n"})
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "withdrawn: []\n"}, "list")
	g := git.WithBound(w.adapter(t), smallBound)
	if _, err := g.TipFile(t.Context(), w.src, contracttest.TipList); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4*smallBound)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "withdrawn: []\n", "big": string(b)}, "big")
	got, err := g.TipFile(t.Context(), w.src, contracttest.TipList)
	pastBound(t, err)
	if got.Cached || got.Commit != "" || got.Bytes != nil {
		t.Errorf("TipFile = %+v; want nothing beside the refusal", got)
	}
}

// TestACacheLargerThanTheBoundStillTakesASmallRelease: the bound counts what
// this run's fetch writes, not what the cache holds.
func TestACacheLargerThanTheBoundStillTakesASmallRelease(t *testing.T) {
	t.Parallel()
	w := grown(t)
	g := w.adapter(t)
	if _, err := g.Fetch(t.Context(), w.src, "v2.0.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := git.WithBound(g, smallBound).Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Fatalf("Fetch into a cache past the bound: %v", err)
	}
}

// TestAFetchThatCannotBeMeasuredIsEnded: where what a fetch wrote cannot be
// measured, it is refused and nothing of it reaches the cache.
func TestAFetchThatCannotBeMeasuredIsEnded(t *testing.T) {
	t.Parallel()
	w := newRemote(t, contracttest.TheRelease())
	g := git.WithMeasure(w.adapter(t), func(string) (int64, error) { return 0, os.ErrPermission })
	_, err := g.Fetch(t.Context(), w.src, "v1")
	if _, ok := errors.AsType[*git.Refused](err); !ok || !strings.Contains(err.Error(), "could not be measured") {
		t.Fatalf("Fetch = %v; want refused, as it could not be measured", err)
	}
	for _, p := range cached(t, w.rels) {
		if filepath.Base(filepath.Dir(p)) == "pack" {
			t.Errorf("the cache holds %s; want no pack", p)
		}
	}
}

// TestACancelledFetchLeavesTheCacheAsItWas: a fetch that is cancelled while
// it receives changes no file of the cache.
func TestACancelledFetchLeavesTheCacheAsItWas(t *testing.T) {
	t.Parallel()
	w := grown(t)
	g := w.adapter(t)
	if _, err := g.Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Fatal(err)
	}
	before := cached(t, w.rels)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g = git.WithMeasure(g, func(string) (int64, error) {
		cancel()
		return 0, nil
	})
	if _, err := g.Fetch(ctx, w.src, "v2.0.0"); err == nil {
		t.Fatal("Fetch of a cancelled run = nil; want its error")
	}
	if after := cached(t, w.rels); !slices.Equal(before, after) {
		t.Errorf("the cache held %q, then %q; want the same", before, after)
	}
}

// TestAFetchPastTheBoundIsEndedWhileGitRuns measures the watch: what a fetch
// of a release past the bound has written, once git has ended, with it and
// without it (a look that comes only after git has ended). The pack is held
// from the look that first finds it past the bound, and its size read after
// Fetch has answered: that look is the watch's last, so what it saw says
// nothing of what git wrote after it. go test -v shows both. Without it the
// whole release is written; with it less, by at least 1 MiB, as two packs of
// one release differ by some bytes. How much less depends on the machine, so
// no more than that is held. It looks every 10 ms, not lookEvery: it holds
// that a look ends git while git writes, not how much lookEvery saves.
func TestAFetchPastTheBoundIsEndedWhileGitRuns(t *testing.T) {
	t.Parallel()
	const size = 64 << 20
	w := newRemote(t, contracttest.TheRelease())
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	files := releaseWith("two\n")
	files["presets/big"] = string(b)
	files[contracttest.TipList] = "withdrawn: []\n"
	commitAll(t, w.home, w.src, files, "two")
	story(t, w.home, w.src, "tag", "v2.0.0")
	written := func(look time.Duration) int64 {
		var pack *os.File
		g := git.WithLook(git.WithBound(w.adapter(t), smallBound), look)
		g = git.WithMeasure(g, func(dir string) (int64, error) {
			n, err := git.PackBytes(dir)
			if pack == nil && n > smallBound {
				pack = largest(t, dir)
			}
			return n, err
		})
		_, err := g.Fetch(t.Context(), w.src, "v2.0.0")
		pastBound(t, err)
		if pack == nil {
			t.Fatal("no look found the fetch past the bound")
		}
		defer func() { _ = pack.Close() }()
		info, err := pack.Stat()
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	with, without := written(10*time.Millisecond), written(time.Hour)
	t.Logf("a fetch of %d MiB past the bound wrote %d MiB with the watch and %d MiB without it", size>>20, with>>20, without>>20)
	if without < size || with > without-1<<20 {
		t.Errorf("wrote %d bytes with the watch and %d without; want the whole release without, and less with", with, without)
	}
}

// largest opens the largest file of dir through a Root, whose handles share
// delete, so the file can still be renamed or removed. It may run beside the
// test's goroutine, so its own errors end no test and answer nil; only a root
// that does not open is fatal, in configtest.Root.
func largest(t *testing.T, dir string) *os.File {
	t.Helper()
	// closed here too: held until the test ends, it would hold the folder
	root := configtest.Root(t, dir)
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		t.Error(err)
		return nil
	}
	var name string
	var most int64 = -1
	for _, e := range entries {
		if info, err := root.Lstat(e.Name()); err == nil && info.Size() > most {
			name, most = e.Name(), info.Size()
		}
	}
	f, err := root.Open(name)
	if err != nil {
		t.Error(err)
		return nil
	}
	return f
}

// TestAFileStillBeingWrittenIsCountedWithWhatItHolds: a look counts what a
// file holds while its writer has it open, and what it has gained at the next.
//
// Risk: a look counts less than the disk holds.
func TestAFileStillBeingWrittenIsCountedWithWhatItHolds(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	f, err := os.Create(filepath.Join(dir, "tmp_pack_1"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var written int64
	for range 2 {
		n, err := f.Write(make([]byte, 3<<20))
		if err != nil {
			t.Fatal(err)
		}
		written += int64(n)
		if got, err := git.PackBytes(dir); err != nil || got != written {
			t.Errorf("packBytes = %d, %v; want %d, what the open file holds", got, err, written)
		}
	}
}
