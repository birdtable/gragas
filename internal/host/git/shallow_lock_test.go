package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/go-files/lock"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// TestTwoRunsFetchOneSourceAtOnce: two tags of one source fetched at the
// same time into one releases cache are both whole.
func TestTwoRunsFetchOneSourceAtOnce(t *testing.T) {
	t.Parallel()
	w := twoReleases(t)
	first, second := w.adapter(t), w.adapter(t)
	var wg sync.WaitGroup
	wg.Go(func() {
		if root, err := first.Fetch(t.Context(), w.src, "v1.0.0"); err != nil {
			t.Error(err)
		} else {
			held(t, string(root), contracttest.TheRelease())
		}
	})
	wg.Go(func() {
		if root, err := second.Fetch(t.Context(), w.src, "v2.0.0"); err != nil {
			t.Error(err)
		} else {
			held(t, string(root), releaseWith("two\n"))
		}
	})
	wg.Wait()
}

// TestAShallowLockLeftByAKilledRunDoesNotStopTheNext: a shallow.lock left in
// the cache's repository by a run that was killed hard stops no later fetch.
func TestAShallowLockLeftByAKilledRunDoesNotStopTheNext(t *testing.T) {
	t.Parallel()
	w := twoReleases(t)
	g := w.adapter(t)
	if _, err := g.Fetch(t.Context(), w.src, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(w.cacheRepo(t), "shallow.lock"), "")
	root, err := g.Fetch(t.Context(), w.src, "v2.0.0")
	if err != nil {
		t.Fatalf("Fetch over a left lock: %v", err)
	}
	held(t, string(root), releaseWith("two\n"))
}

// TestAFetchWaitsForAnotherRunsLockAndNotWithoutEnd: while another run holds
// the lock of the source's cache repository, a fetch writes nothing there,
// leaves that run's shallow.lock, and ends; once the lock is let go of, the
// next one goes through.
func TestAFetchWaitsForAnotherRunsLockAndNotWithoutEnd(t *testing.T) {
	t.Parallel()
	w := twoReleases(t)
	g := git.WithLockWait(w.adapter(t), 200*time.Millisecond)
	if _, err := g.Fetch(t.Context(), w.src, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	repo := w.cacheRepo(t)
	rels := configtest.Root(t, w.rels)
	other, err := lock.TakeIn(rels, strings.TrimSuffix(filepath.Base(repo), ".git")+".lock", "")
	if err != nil {
		t.Fatalf("the lock of the cache's repository: %v", err)
	}
	left := filepath.Join(repo, "shallow.lock")
	writeFile(t, left, "")
	if root, err := g.Fetch(t.Context(), w.src, "v2.0.0"); err == nil || !strings.Contains(err.Error(), "held by another run") {
		t.Errorf("Fetch under another run's lock = %q, %v; want that the cache is held", root, err)
	}
	if _, err := os.Lstat(left); err != nil {
		t.Errorf("the shallow.lock of the run that holds the lock: %v; want it left", err)
	}
	if err := other.Release(); err != nil {
		t.Fatal(err)
	}
	root, err := g.Fetch(t.Context(), w.src, "v2.0.0")
	if err != nil {
		t.Fatalf("Fetch after the lock was let go of: %v", err)
	}
	held(t, string(root), releaseWith("two\n"))
}
