package fs_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// swappable is a state folder reached through a folder link, a junction on
// Windows: top/a leads to top/x, and the state folder is top/a/state. turn
// points a at top/y instead, as go-files' confine.Remove and LinkFolder make
// it, the way a hostile link or junction would be turned once a lock is taken.
type swappable struct {
	top, x, y, dir string
	root           *os.Root
}

func newSwappable(t *testing.T) *swappable {
	t.Helper()
	top, err := confine.Resolve(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	s := &swappable{top: top, x: filepath.Join(top, "x"), y: filepath.Join(top, "y"), dir: filepath.Join(top, "a", "state")}
	for _, d := range []string{s.x, s.y} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	s.root = configtest.Root(t, top)
	if err := confine.LinkFolder(s.root, s.x, "a"); err != nil {
		t.Fatalf("link a to x: %v", err)
	}
	return s
}

// turn points a at y.
func (s *swappable) turn(t *testing.T) {
	t.Helper()
	if err := confine.Remove(s.root, "a"); err != nil {
		t.Fatalf("remove the link a: %v", err)
	}
	if err := confine.LinkFolder(s.root, s.y, "a"); err != nil {
		t.Fatalf("link a to y: %v", err)
	}
}

// holds is what the folder at dir holds, sorted, nil when it is missing.
func holds(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return out
}

// TestAWriteUnderTheLockGoesThroughTheFolderItWasTakenIn: once
// the lock is taken in the state folder top/a/state, with a leading to x, a is
// turned to y. The removal of the note at Release still lands in x/state, the
// folder the lock was taken in. Nothing is made in y.
//
// Plant, run by hand: the note's removal back on its path (os.Remove of
// filepath.Join(Dir, note)) leaves x's note behind, and the release check is
// red. TestALockWhoseFolderIsSwappedBeforeTheTakeIsRefused
// plants the swap before the take; this one plants it after.
func TestAWriteUnderTheLockGoesThroughTheFolderItWasTakenIn(t *testing.T) {
	t.Parallel()
	s := newSwappable(t)
	l := &hostfs.Lock{Dir: s.dir, Clock: lockInstant()}
	h, err := l.Take(t.Context(), "r", model.RootLock)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(s.x, "state")
	if got := holds(t, state); len(got) != 2 {
		t.Fatalf("control: x/state holds %v after the take, want the lock file and its note", got)
	}

	s.turn(t)
	if got := holds(t, s.y); got != nil {
		t.Errorf("y holds %v after the turn, want nothing", got)
	}
	if err := l.Release(h); err != nil {
		t.Fatalf("release after the turn: %v", err)
	}
	if slices.ContainsFunc(holds(t, state), func(n string) bool { return strings.HasSuffix(n, ".holder") }) {
		t.Errorf("x/state holds %v after Release, want the note removed where it was written", holds(t, state))
	}
	if got := holds(t, s.y); got != nil {
		t.Errorf("y holds %v after Release, want nothing", got)
	}
}
