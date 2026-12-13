package release_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func held(t *testing.T, w *porttest.World, hash string) (release.Fetched, error) {
	t.Helper()
	p := w.Ports()
	return release.Held(t.Context(), p.Medium, p.Remote, p.Tree, cache, release.Want{Source: source, Version: version, ContentHash: hash, Field: field})
}

// TestHeldReadsTheCacheAloneAndFetchesNothing: a release the source holds
// and the cache does not is port.ErrNotFetched, and the cache still holds
// none after; once fetched, the cached copy is answered, not fresh. A wrong
// hash is refused naming HashMismatch, and a copy changed in the cache is
// refused as a mismatch; each leaves the copy where it is. Planted
// failure: Held that calls Medium.Release or Discard, or reads a cached copy
// without the checks.
func TestHeldReadsTheCacheAloneAndFetchesNothing(t *testing.T) {
	t.Parallel()
	hash := fingerprintOf(releaseFiles())
	w := world(t, releaseFiles())
	if _, err := held(t, w, hash); !errors.Is(err, port.ErrNotFetched) {
		t.Fatalf("Held before a fetch = %v; want port.ErrNotFetched", err)
	}
	if root := cached(t, w); root != "" {
		t.Fatalf("Held fetched the release to %s", root)
	}
	if _, err := fetch(t, w, hash, nil); err != nil {
		t.Fatal(err)
	}
	got, err := held(t, w, hash)
	if err != nil || got.Fresh || got.Hash != hash || len(got.List.Files) != len(releaseFiles()) {
		t.Fatalf("Held of the fetched release = %+v, %v; want the cached copy", got, err)
	}

	other := "t2:" + strings.Repeat("1", 64)
	_, err = held(t, w, other)
	refusedAs(t, err, release.HashMismatch, other)
	if cached(t, w) == "" {
		t.Fatal("Held removed the cached copy over a hash it was not asked to keep")
	}

	changed := maps.Clone(releaseFiles())
	changed["rulebook.yaml"] = "rulebook: changed\n"
	w.Seed(string(cached(t, w)), changed)
	_, err = held(t, w, hash)
	refusedAs(t, err, release.HashMismatch, "the tag's message", hash)
	if c, _ := w.File(cached(t, w), "rulebook.yaml"); c != changed["rulebook.yaml"] {
		t.Errorf("after Held rulebook.yaml is %q; want the changed copy left as it was", c)
	}
}

// TestHeldWithNoGitIsNotReady: a run whose Remote is unready ends
// *release.NotReady naming git, never port.ErrNotFetched.
func TestHeldWithNoGitIsNotReady(t *testing.T) {
	t.Parallel()
	w := world(t, releaseFiles())
	w.RemoteMissing()
	_, err := held(t, w, fingerprintOf(releaseFiles()))
	if _, ok := errors.AsType[*release.NotReady](err); !ok || errors.Is(err, port.ErrNotFetched) {
		t.Fatalf("Held with no git = %v; want *release.NotReady", err)
	}
}
