package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestInitOverWrittenFilesWithTheLockTakenAway: the way out of a lock of
// another form, over files written through a plugin. init goes through, init
// --agents lists them again, and one a person changed since is not replaced
// before a plan has named it.
//
// Risk: a person's edit lost by following the way out, or files no later run
// knows to be gragas's.
func TestInitOverWrittenFilesWithTheLockTakenAway(t *testing.T) {
	t.Parallel()
	const at = ".helper/RULES.md"
	setUp := func(t *testing.T) (*journalProcess, string) {
		t.Helper()
		j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
		fromTheRelease(j)
		runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
		lock := j.file(agentLockPath)
		_, listed, ok := strings.Cut(lock, `"written":[`)
		listed, _, _ = strings.Cut(listed, "]")
		if !ok || !strings.Contains(listed, at) {
			t.Fatalf("the lock lists no %s: %s", at, lock)
		}
		if err := j.sc.out.Ports().Writer.Remove(j.root, agentLockPath); err != nil {
			t.Fatal(err)
		}
		return j, `"written":[` + listed + "]"
	}
	t.Run("as gragas wrote it", func(t *testing.T) {
		t.Parallel()
		j, listed := setUp(t)
		index := j.file(at)
		runs(t, j, exit.Done, "init", "--apply")
		runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
		if got := j.file(agentLockPath); !strings.Contains(got, listed) {
			t.Errorf("the lock does not list %s again: %s", listed, got)
		}
		if got := j.file(at); got != index {
			t.Errorf("%s holds %q, want it as it was", at, got)
		}
	})
	t.Run("changed since", func(t *testing.T) {
		t.Parallel()
		j, _ := setUp(t)
		if err := j.sc.out.Ports().Writer.Replace(j.root, at, []byte("mine\n")); err != nil {
			t.Fatal(err)
		}
		runs(t, j, exit.Done, "init", "--apply")
		said := inOneLine(runs(t, j, exit.Declined, "init", "--agents", "helper"))
		if got := j.file(at); got != "mine\n" || !strings.Contains(said, at) || !strings.Contains(said, "gragas did not write") {
			t.Errorf("the plan leaves %q and says:\n%s", got, said)
		}
	})
}
