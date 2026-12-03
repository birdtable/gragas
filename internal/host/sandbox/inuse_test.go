package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/lock"
)

// TestLeftBesideAPrepareMakesAndRemovesNoLockFile: Left over a folder
// Prepare has made and not yet locked counts it and makes nothing in the base;
// over a lock file no run holds it leaves the file. Prepare's steps then hold
// the folder, and a Sweep leaves it. Risk: a Left that removes a lock file a
// Prepare has just taken, so a later Sweep takes a fresh one and removes the
// folder a run is using.
func TestLeftBesideAPrepareMakesAndRemovesNoLockFile(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(filestest.Private(t))
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{Dir: dir})
	base, err := s.base(true)
	if err != nil {
		t.Fatal(err)
	}
	top, err := s.held(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := top.Close(); err != nil {
			t.Error(err)
		}
	})
	// Prepare's first step: the pending folder, with no lock file yet.
	made, fresh, err := confine.MkdirFresh(top, pending)
	if err != nil {
		t.Fatal(err)
	}
	if err := made.Close(); err != nil {
		t.Fatal(err)
	}
	// A file made in the base and removed again would move its time.
	old := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(base, old, old); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Left(); err != nil || n != 1 {
		t.Fatalf("Left over a folder with no lock file = %d, %v; want 1", n, err)
	}
	if fi, err := os.Stat(base); err != nil || !fi.ModTime().Equal(old) {
		t.Errorf("Left changed the base (%v): it makes and removes no lock file", err)
	}
	// Prepare's second step makes the lock file; a Left that finds it free
	// leaves it.
	name := prefix + strings.TrimPrefix(fresh, pending)
	l, err := lock.TakeIn(top, lockOf(name), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Left(); err != nil || n != 1 {
		t.Fatalf("Left over a free lock file = %d, %v; want 1", n, err)
	}
	if _, err := top.Lstat(lockOf(name)); err != nil {
		t.Fatalf("Left removed the lock file: %v", err)
	}
	// Prepare holds the lock, names the folder and keeps the lock.
	held, err := lock.TakeIn(top, lockOf(name), "")
	if err != nil {
		t.Fatalf("Prepare's take: %v", err)
	}
	if err := confine.RenameNoReplace(top, fresh, name); err != nil {
		t.Fatal(err)
	}
	s.keep(name, held)
	t.Cleanup(func() {
		if err := s.let(name).Release(); err != nil {
			t.Error(err)
		}
	})
	n, inUse, err := s.Sweep()
	if err != nil || n != 0 || len(inUse) != 1 {
		t.Errorf("Sweep = %d, in use %q, %v; want the held folder left and named", n, inUse, err)
	}
	if _, err := top.Lstat(name); err != nil {
		t.Errorf("Sweep removed the folder a run holds: %v", err)
	}
}
