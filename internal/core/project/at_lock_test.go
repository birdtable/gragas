package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// bumpedPin is a project whose pin was bumped to 1.1.0 and fetched, with the
// release 1.0.0 the lock names fetched too: Load reads 1.1.0.
func bumpedPin(t *testing.T, fetchLocked bool) (*porttest.World, project.Loaded) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedRelease(releaseFrom, "v1.0.0", map[string]string{"parts.yaml": "layers: []\n"})
	w.SeedRelease(releaseFrom, "v1.1.0", map[string]string{"parts.yaml": "layers: []\n", "added.yaml": "x: 1\n"})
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

func lockOf(version string) *model.ProjectLock {
	return &model.ProjectLock{Release: model.LockRelease{Rulebook: "rulebook", Version: version}}
}

// TestAtLockReadsTheReleaseTheLockNamesNotThePins: a pin bumped past the lock
// is read at the lock's release, with that tree's own sum, and a lock that is
// not behind the pin, or none, leaves the pin as it is (S14).
func TestAtLockReadsTheReleaseTheLockNamesNotThePins(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, true)
	p := w.Ports()
	got, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lockOf("1.0.0"), held)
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
		same, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lock, held)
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
	_, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lockOf("1.0.0"), held)
	notReady(t, err, "release 1.0.0", "which the lock names", "not in the releases cache")
}

// held is the check of a copy the lock's digest holds: it holds every copy.
func held(model.Root) error { return nil }

// TestAtLockOfACopyTheHoldRefusesIsNotRead: the caller's check of the lock's
// digest decides, and a copy it refuses is a refusal naming the pin's file and
// the release, never the copy read.
func TestAtLockOfACopyTheHoldRefusesIsNotRead(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, true)
	p := w.Ports()
	refuse := func(model.Root) error { return errors.New("digest sentinel differs") }
	got, err := project.AtLock(t.Context(), p.Tree, p.Remote, l, lockOf("1.0.0"), refuse)
	var pe *project.PinError
	if !errors.As(err, &pe) || !strings.Contains(err.Error(), "digest sentinel differs") || !strings.Contains(err.Error(), "release 1.0.0") {
		t.Fatalf("AtLock = %+v, %v, want a *project.PinError naming release 1.0.0 and the check's reason", got.Pin, err)
	}
}
