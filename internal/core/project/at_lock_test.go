package project_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	rel "github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// bumpedPin is a project whose pin was bumped to 1.1.0 and fetched, with the
// release 1.0.0 the lock names fetched too: Load reads 1.1.0.
func bumpedPin(t *testing.T, fetchLocked bool) (*porttest.World, project.Loaded) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedRelease(releaseFrom, "v1.0.0", listed(map[string]string{"parts.yaml": "layers: []\n", lockedBundlePath: lockedBundle}))
	w.SeedRelease(releaseFrom, "v1.1.0", listed(map[string]string{"parts.yaml": "layers: []\n", "added.yaml": "x: 1\n", lockedBundlePath: "{}\n"}))
	r := w.Ports().Remote
	if fetchLocked {
		if _, err := r.Fetch(t.Context(), releaseFrom, "v1.0.0"); err != nil {
			t.Fatal(err)
		}
	}
	book, err := r.Fetch(t.Context(), releaseFrom, "v1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	pin := strings.Replace(pinOfRelease(sum), "version: 1.0.0", "version: 1.1.0", 1)
	w.Seed(repoDir, git(map[string]string{pinName: pin}))
	l, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, r, repoDir, pinName)
	if err != nil {
		t.Fatalf("Load = %v", err)
	}
	return w, l
}

const (
	lockedBundlePath = "release/bundle.json"
	lockedBundle     = "{\"release\": \"1.0.0\"}\n"
)

// listed is files with the digest list a release holds, naming each.
func listed(files map[string]string) map[string]string {
	l := rel.List{Format: model.FormatVersion, Contract: "1.0"}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		l.Files = append(l.Files, rel.Entry{Path: p, Digest: digest.Hex([]byte(files[p]))})
	}
	out := maps.Clone(files)
	out[rel.ListPath] = string(rel.MarshalList(l))
	return out
}

// lockOf is a lock whose release is version, holding the bundle of the
// release 1.0.0 the tests fetch.
func lockOf(version string) *model.ProjectLock {
	return &model.ProjectLock{BundleDigest: digest.Prefixed([]byte(lockedBundle)), Release: model.LockRelease{Rulebook: "rulebook", Version: version}}
}

// TestAtLockReadsTheReleaseTheLockNamesNotThePins: a pin bumped past the lock
// is read at the lock's release, with that tree's own sum, and a lock that is
// not behind the pin, or none, leaves the pin as it is (S14).
func TestAtLockReadsTheReleaseTheLockNamesNotThePins(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, true)
	p := w.Ports()
	got, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lockOf("1.0.0"))
	if err != nil {
		t.Fatalf("AtLock = %v", err)
	}
	if got.Pin.Version != "1.0.0" || got.Pin.ContentHash == l.Pin.ContentHash || got.Pin.ContentHash == "" {
		t.Errorf("AtLock's pin = %q %q, want version 1.0.0 and the sum of that tree, not %q", got.Pin.Version, got.Pin.ContentHash, l.Pin.ContentHash)
	}
	if _, err := p.Tree.Read(got.Rulebook, "added.yaml"); err == nil {
		t.Error("AtLock's rulebook holds a file only release 1.1.0 has")
	}
	if key, _ := project.BookKey(got); key == "" || strings.Contains(key, "1.1.0") {
		t.Errorf("the index key = %q, want the lock's release", key)
	}
	for name, lock := range map[string]*model.ProjectLock{"no lock": nil, "a lock at the pin": lockOf("1.1.0")} {
		same, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lock)
		if err != nil || same.Pin.Version != "1.1.0" || same.Rulebook != l.Rulebook {
			t.Errorf("%s: AtLock = %+v, %v, want the pin's release as Load read it", name, same.Pin, err)
		}
	}
}

// TestAtLockOfAReleaseNotInTheCacheIsNotReadAndNamesIt: the lock's release is
// never fetched by a read, and its absence is not ready, naming the release.
func TestAtLockOfAReleaseNotInTheCacheIsNotReadAndNamesIt(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, false)
	p := w.Ports()
	_, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lockOf("1.0.0"))
	notReady(t, err, "release 1.0.0", "which the lock names", "not in the releases cache")
}

// TestAtLockOfACachedCopyTheLocksDigestDoesNotHoldIsNotRead: the lock's
// bundle_digest holds the cached copy of its release, so a copy edited on the
// disk after it was fetched, one whose list gives the bundle another digest,
// and a lock naming another bundle are each refused, naming the lock's digest.
func TestAtLockOfACachedCopyTheLocksDigestDoesNotHoldIsNotRead(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		edit func(*porttest.World, model.Root)
		lock func(*model.ProjectLock)
	}{
		"bundle edited": {edit: func(w *porttest.World, book model.Root) {
			w.Seed(string(book), map[string]string{lockedBundlePath: "{\"release\": \"edited\"}\n"})
		}},
		"list gives another digest": {edit: func(w *porttest.World, book model.Root) {
			other := listed(map[string]string{lockedBundlePath: "{}\n"})
			w.Seed(string(book), map[string]string{rel.ListPath: other[rel.ListPath]})
		}},
		"lock names another bundle": {lock: func(l *model.ProjectLock) { l.BundleDigest = digest.Prefixed([]byte("{}\n")) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l := bumpedPin(t, true)
			p := w.Ports()
			lock := lockOf("1.0.0")
			if tc.edit != nil {
				book, err := p.Remote.Fetched(t.Context(), releaseFrom, "v1.0.0")
				if err != nil {
					t.Fatal(err)
				}
				tc.edit(w, book)
			}
			if tc.lock != nil {
				tc.lock(lock)
			}
			got, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lock)
			if err == nil {
				t.Fatalf("AtLock read the copy: %+v", got.Pin)
			}
			if !strings.Contains(err.Error(), lock.BundleDigest) {
				t.Errorf("AtLock = %v, want it to name the lock's bundle_digest %s", err, lock.BundleDigest)
			}
		})
	}
}
