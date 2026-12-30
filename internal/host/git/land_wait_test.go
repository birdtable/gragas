package git_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/lock"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// fetchedOnce is a world whose v1 is in the cache, and the name of the lock
// of the source's cache repository.
func fetchedOnce(t *testing.T) (remoteWorld, *git.Git, string) {
	t.Helper()
	w := twoReleases(t)
	g := w.adapter(t)
	if _, err := g.Fetch(t.Context(), w.src, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	return w, g, strings.TrimSuffix(filepath.Base(w.cacheRepo(t)), ".git") + ".lock"
}

// holdLock takes the lock named name of w's releases cache, as another run.
func holdLock(t *testing.T, w remoteWorld, name string) *lock.Lock {
	t.Helper()
	rels := configtest.Root(t, w.rels)
	l, err := lock.TakeIn(rels, name, "")
	if err != nil {
		t.Fatalf("the lock of the cache's repository: %v", err)
	}
	return l
}

// TestAFetchCancelledWhileTheCacheIsHeldSaysSo: a run that is ended while
// another run holds the lock says that it was ended, not that the cache is
// held.
func TestAFetchCancelledWhileTheCacheIsHeldSaysSo(t *testing.T) {
	t.Parallel()
	w, g, name := fetchedOnce(t)
	other := holdLock(t, w, name)
	t.Cleanup(func() { _ = other.Release() })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// the last look at what was received comes just before the lock
	g = git.WithMeasure(g, func(string) (int64, error) {
		cancel()
		return 0, nil
	})
	_, err := g.Fetch(ctx, w.src, "v2.0.0")
	if err == nil || strings.Contains(err.Error(), "held by another run") || !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("Fetch = %v; want that the run was cancelled", err)
	}
}

// TestALockThatCannotBeTakenIsNotSaidToBeHeld: a lock file that cannot be
// opened is named as that.
func TestALockThatCannotBeTakenIsNotSaidToBeHeld(t *testing.T) {
	t.Parallel()
	w, g, name := fetchedOnce(t)
	if err := os.Remove(filepath.Join(w.rels, name)); err != nil {
		t.Fatal(err)
	}
	mkdir(t, filepath.Join(w.rels, name))
	_, err := g.Fetch(t.Context(), w.src, "v2.0.0")
	if err == nil || !strings.Contains(err.Error(), "could not be taken") {
		t.Errorf("Fetch = %v; want that the lock could not be taken", err)
	}
}

// TestWhatAFetchReceivesLiesOutsideTheReleasesCache: the folder a fetch is
// received in is one a later run takes away, not one of the cache.
func TestWhatAFetchReceivesLiesOutsideTheReleasesCache(t *testing.T) {
	t.Parallel()
	w := newRemote(t, contracttest.TheRelease())
	var seen string
	g := git.WithMeasure(w.adapter(t), func(dir string) (int64, error) {
		seen = dir
		return 0, nil
	})
	if _, err := g.Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(w.rels, seen); seen == "" || err == nil && !strings.HasPrefix(rel, "..") {
		t.Errorf("the fetch was received in %q; want a folder outside %q", seen, w.rels)
	}
	if _, err := os.Lstat(seen); err == nil {
		t.Errorf("%s is still there after the fetch", seen)
	}
}

// TestAReleaseFetchMayTakeTenMinutes: the time of a release's fetch.
func TestAReleaseFetchMayTakeTenMinutes(t *testing.T) {
	t.Parallel()
	w := newRemote(t, contracttest.TheRelease())
	var said []string
	g := w.hostAdapter(t, func(cfg *git.Config) { cfg.Note = func(s string) { said = append(said, s) } })
	if got := git.ReleaseTime(g); got != 10*time.Minute {
		t.Errorf("a release's fetch may take %s; want 10 minutes", got)
	}
	if _, err := g.Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Fatal(err)
	}
	if len(said) != 1 || !strings.HasSuffix(said[0], "this may take up to 10 minutes") {
		t.Errorf("said %q; want one line that says 10 minutes", said)
	}
}

// TestATipReceivedAndNotTakenInIsNotSaidToBeUnreached: the source answered,
// and the cache, held by another run, did not take in what it sent.
func TestATipReceivedAndNotTakenInIsNotSaidToBeUnreached(t *testing.T) {
	t.Parallel()
	w, g, name := fetchedOnce(t)
	g = git.WithLockWait(g, time.Second)
	var other *lock.Lock
	g = git.WithMeasure(g, func(string) (int64, error) {
		if other == nil {
			other = holdLock(t, w, name)
			// registered after the lock's root, so released before it is looked at
			t.Cleanup(func() { _ = other.Release() })
		}
		return 0, nil
	})
	_, err := g.TipFile(t.Context(), w.src, "rulebook.yaml")
	if !errors.Is(err, port.ErrNotFetched) || strings.Contains(err.Error(), "could not be reached") ||
		!strings.Contains(err.Error(), "the cache could not take in") {
		t.Errorf("TipFile = %v; want that the cache did not take it in", err)
	}
}

func TestAKeptTipSaysWhyTheOneReceivedWasNotTakenIn(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{contracttest.TipList: "withdrawn: []\n"})
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "withdrawn: []\n"}, "list")
	g := w.adapter(t)
	if _, err := g.TipFile(t.Context(), w.src, contracttest.TipList); err != nil {
		t.Fatal(err)
	}
	name := strings.TrimSuffix(filepath.Base(w.cacheRepo(t)), ".git") + ".lock"
	commitAll(t, w.home, w.src, map[string]string{"more": "one\n"}, "more")
	g = git.WithLockWait(g, time.Second)
	var other *lock.Lock
	g = git.WithMeasure(g, func(string) (int64, error) {
		if other == nil {
			other = holdLock(t, w, name)
			// registered after the lock's root, so released before it is looked at
			t.Cleanup(func() { _ = other.Release() })
		}
		return 0, nil
	})
	tip, err := g.TipFile(t.Context(), w.src, contracttest.TipList)
	if err != nil || !tip.Cached || tip.Unread != "was read, but the cache could not take in what it sent" {
		t.Errorf("TipFile = %+v, %v; want the kept tip, and that the cache did not take in the new one", tip, err)
	}
}
