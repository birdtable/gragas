package root

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
)

// TestACheckIsNotARecordedRun: check writes files of its own, so it runs
// while another run holds the lock and with no state folder, and a rulebook's
// check writes nothing. Planted failure: check claimed as a writing run, which
// ends busy, or not ready, in a hook or in CI.
func TestACheckIsNotARecordedRun(t *testing.T) {
	t.Parallel()
	held := refusingRunLock{err: fmt.Errorf("held by another run since 5: %w", port.ErrHeld)}
	for name, plant := range map[string]func(p *Process){
		"the lock held":   func(p *Process) { p.World.Lock = held },
		"no state folder": func(p *Process) { p.Config.StateDir = "" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := newJournal(t, nil, "check")
			code := want.run()
			j := newJournal(t, nil, "check")
			plant(&j.p)
			before := len(j.sc.out.Writes)
			got := j.run()
			said := j.told() + sayOf(j)
			if got != code || strings.Contains(said, "another gragas run") || len(j.runs()) > 0 || len(j.sc.out.Writes) != before {
				t.Errorf("exit %d, want %d, runs %d, writes %d:\n%s", got, code, len(j.runs()), len(j.sc.out.Writes)-before, said)
			}
		})
	}
}

// TestAProjectsCheckWritesWhileTheLockIsHeld: it keeps the holds file under
// another run, as with the lock free. Planted failure: the file left unwritten
// there. The state file is not judged here: init has written it already, so
// that it is there after a check says nothing.
func TestAProjectsCheckWritesWhileTheLockIsHeld(t *testing.T) {
	t.Parallel()
	run := func(held bool) (*journalProcess, int) {
		j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
		j.sc.out.Seed(".", map[string]string{".git": gitFile})
		parent, _ := j.p.Config.CacheParent() // as this system spells it
		j.sc.out.Seed(parent, nil)
		if code := j.run(); code != exit.Done {
			t.Fatalf("init ends %d\n%s", code, j.told())
		}
		if held {
			j.p.World.Lock = refusingRunLock{err: fmt.Errorf("held by another run since 5: %w", port.ErrHeld)}
		}
		j.p.Args = []string{"check"}
		return j, j.run()
	}
	free, want := run(false)
	j, got := run(true)
	if got != want || !free.has(".gragas/holds.json") || !j.has(".gragas/holds.json") {
		t.Errorf("exit %d, want %d, and a holds file with the lock free and held\n%s\n%s", got, want, free.told(), j.told())
	}
}
