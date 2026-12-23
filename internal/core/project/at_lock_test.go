package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
		if _, err := releasedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v1.0.0"); err != nil {
			t.Fatal(err)
		}
	}
	book, err := releasedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	pin := strings.Replace(pinOfRelease(sum), `"version":"1.0.0"`, `"version":"1.1.0"`, 1)
	w.Seed(repoDir, git(map[string]string{pinName: pin}))
	l, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: r}, repoDir, pinName)
	if err != nil {
		t.Fatalf("Load = %v", err)
	}
	return w, l
}

func lockOf(version string) *model.LockRecord {
	return &model.LockRecord{Release: "rulebook", Version: version}
}

// lockHolding is the lock of release version whose fingerprint is the sum of
// the cached copy, as the lock's writer sets it.
func lockHolding(t *testing.T, w *porttest.World, version string) *model.LockRecord {
	t.Helper()
	book, err := releasedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v"+version)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := w.Ports().Remote.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	lock := lockOf(version)
	lock.Fingerprint = sum
	return lock
}

// TestAtLockReadsTheReleaseTheLockNamesNotThePins: a pin bumped past the lock
// is read at the lock's release, with that tree's own sum, and a lock that is
// not behind the pin, or none, leaves the pin as it is (S14).
func TestAtLockReadsTheReleaseTheLockNamesNotThePins(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, true)
	p := w.Ports()
	got, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lockHolding(t, w, "1.0.0"), held)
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
	for name, lock := range map[string]*model.LockRecord{"no lock": nil, "a lock at the pin": lockOf("1.1.0")} {
		same, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lock, held)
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
	_, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lockOf("1.0.0"), held)
	notReady(t, err, "release 1.0.0", "which the lock names", "not in the releases cache")
}

// held is the check of a copy the lock's digest holds: it holds every copy.
func held(model.Root, model.TreeSum) error { return nil }

// TestAtLockOfACopyTheHoldRefusesIsNotRead: the caller's check of the lock's
// digest decides, and a copy it refuses is a refusal naming the pin's file and
// the release, never the copy read.
func TestAtLockOfACopyTheHoldRefusesIsNotRead(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, true)
	p := w.Ports()
	refuse := func(model.Root, model.TreeSum) error { return errors.New("digest sentinel differs") }
	got, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lockOf("1.0.0"), refuse)
	var pe *project.PinError
	if !errors.As(err, &pe) || !strings.Contains(err.Error(), "digest sentinel differs") || !strings.Contains(err.Error(), "release 1.0.0") {
		t.Fatalf("AtLock = %+v, %v, want a *project.PinError naming release 1.0.0 and the check's reason", got.Pin, err)
	}
}

// TestAtLockRefusesALockOfAnotherRulebook: a lock that holds a release of
// another rulebook than the pin names is refused at the pin, at the pin's
// version and at another, and neither release is read; a folder pin is left
// as it is.
//
// Risk: a pin moved by hand to another rulebook at the lock's version is read
// as accepted, so the project is judged by rules nobody accepted. Planted: the
// rulebook comparison taken out reads the pin's release at the same version
// and the lock's version from the pin's source at another.
func TestAtLockRefusesALockOfAnotherRulebook(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"1.1.0", "1.0.0"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			w, l := bumpedPin(t, true)
			p := w.Ports()
			lock := lockOf(version)
			lock.Release = "other"
			got, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lock, held)
			var pe *project.PinError
			if !errors.As(err, &pe) || !strings.Contains(err.Error(), "the pin names the rulebook rulebook, and the lock holds a release of other") {
				t.Fatalf("AtLock = %+v, %v, want a *project.PinError naming both rulebooks", got.Pin, err)
			}
		})
	}
	w, l := bumpedPin(t, true)
	p := w.Ports()
	l.Pin.Version = ""
	lock := lockOf("1.0.0")
	lock.Release = "other"
	if got, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lock, held); err != nil || got.Rulebook != l.Rulebook {
		t.Errorf("a folder pin: AtLock = %+v, %v, want it as Load read it", got.Pin, err)
	}
}

// TestAtLockRefusesACopyWhoseSumIsNotTheLocksFingerprint: a file added to the
// cached copy of the lock's release is a copy no digest in the lock names, and
// the copy's sum is not the lock's fingerprint, so the copy is refused naming
// both and is not read.
//
// Risk: a file added to the cache's copy changes what check holds the project
// to, and no check says so. Planted: the comparison of the sum with the lock's
// fingerprint taken out reads the copy with the added file.
func TestAtLockRefusesACopyWhoseSumIsNotTheLocksFingerprint(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, true)
	p := w.Ports()
	lock := lockHolding(t, w, "1.0.0")
	book, err := releasedRoot(t.Context(), p.Medium, releaseFrom, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(string(book), map[string]string{"planted.yaml": "x: 1\n"})
	got, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lock, held)
	var refused *project.CopyRefused
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "the lock's fingerprint is "+lock.Fingerprint) || !strings.Contains(err.Error(), "has content hash t2:") {
		t.Fatalf("AtLock = %+v, %v, want a *project.CopyRefused naming the copy's sum and the lock's fingerprint", got.Pin, err)
	}
	// a fingerprint is any text that is not empty, so a login too
	lock.Fingerprint = lockLogin
	_, err = project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lock, held)
	if !errors.As(err, &refused) || strings.Contains(err.Error(), "bob:zq") {
		t.Errorf("a login as the fingerprint: %v", err)
	}
}
