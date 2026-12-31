package configtest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// ending is a test whose end the row runs itself, to read what it would fail by.
type ending struct {
	testing.TB

	cleanups []func()
	failed   []string
}

func (e *ending) Cleanup(f func()) { e.cleanups = append(e.cleanups, f) }

func (e *ending) Errorf(format string, args ...any) { e.failed = append(e.failed, format) }

func (e *ending) end() {
	for len(e.cleanups) > 0 {
		last := e.cleanups[len(e.cleanups)-1]
		e.cleanups = e.cleanups[:len(e.cleanups)-1]
		last()
	}
}

// opens is a helper as a test has them: it asks for the look, opens a file in a
// temporary folder of e's test and, if it closes, registers the close.
func opens(t *testing.T, e *ending, closes bool) {
	t.Helper()
	configtest.NoOpenFiles(e)
	f, err := os.Create(filepath.Join(testenv.TempDir(t), "held"))
	if err != nil {
		t.Fatal(err)
	}
	closed := func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}
	if closes {
		e.Cleanup(closed)
		return
	}
	t.Cleanup(closed)
}

// faultsOfOneHeld is how many faults the library's own look reports here for
// one file held open: one where it can read what a process holds, and none
// where it cannot.
func faultsOfOneHeld(t *testing.T) int {
	t.Helper()
	dir := testenv.TempDir(t)
	f, err := os.Create(filepath.Join(dir, "held"))
	if err != nil {
		t.Fatal(err)
	}
	e := &ending{TB: t}
	testenv.NoOpenFiles(e, dir)
	e.end()
	// closed here, not at the end: the rows look at this test's folders too
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return len(e.failed)
}

func TestAHelperThatLeavesAFileOpenFailsItsTest(t *testing.T) {
	t.Parallel()
	want := faultsOfOneHeld(t)
	e := &ending{TB: t}
	opens(t, e, false)
	e.end()
	if len(e.failed) != want || want == 1 && !strings.Contains(e.failed[0], "still open") {
		t.Errorf("failed by %q, want %d file still open", e.failed, want)
	}
}

// The second helper's look must not come before the first helper's close.
func TestTwoHelpersThatCloseFailNothing(t *testing.T) {
	t.Parallel()
	e := &ending{TB: t}
	opens(t, e, true)
	opens(t, e, true)
	e.end()
	if len(e.failed) != 0 {
		t.Errorf("failed by %q, want nothing", e.failed)
	}
}
