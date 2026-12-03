package root

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// notMineLock answers every Take of the run lock with the refusal of a state
// folder another account owns, as the host says it.
func notMineLock() refusingRunLock {
	return refusingRunLock{err: fmt.Errorf("the state folder /made/up/state is owned by account 7, and this run is account 0: nothing is written: %w", port.ErrNotOwner)}
}

// TestALockInAnotherAccountsFolderIsRefusedAndWritesNothing: the run lock
// refuses a state folder another account owns, so cache clear --apply ends
// refused with the host's sentence and the line to type, takes no lock and
// records nothing, as a held lock does. Risk: root running cache clear
// --apply over another account's state folder, its refusal said as a
// failure or a busy lock.
func TestALockInAnotherAccountsFolderIsRefusedAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := world(t)
	code, sc, _ := cacheRun(t.Context(), t, f, func(p *Process) { p.World.Lock = notMineLock() }, "--apply")
	said := sc.output()
	if code != exit.Refused || len(f.Runs) != 0 {
		t.Fatalf("exit %d, runs %d, want refused and nothing recorded; said:\n%s", code, len(f.Runs), said)
	}
	for _, says := range []string{"the state folder /made/up/state is owned by account 7", "as the account that owns that folder: gragas cache clear --apply"} {
		if !strings.Contains(said, says) {
			t.Errorf("the run does not say %q:\n%s", says, said)
		}
	}
}

// TestEveryCommandThatWritesEndsRefusedOverAnotherAccountsLock: the lock is
// taken for every command given --apply that writes, so cache clear --apply
// ends refused, and declares it. Risk: a writing
// command ending on a word its registry row does not declare.
func TestEveryCommandThatWritesEndsRefusedOverAnotherAccountsLock(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"cache", "clear", "--apply"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			f := world(t)
			p, _ := process(t, f, args...)
			p.World.Lock = notMineLock()
			code, sc := execute(t.Context(), t, p)
			said := sc.output()
			if code != exit.Refused || len(f.Runs) != 0 || !strings.Contains(said, "the state folder /made/up/state is owned by account 7") {
				t.Fatalf("exit %d, runs %d, want refused and nothing recorded; said:\n%s", code, len(f.Runs), said)
			}
			declared := false
			for _, c := range commands().Rows() {
				if c.Name == args[0] {
					declared = slices.Contains(c.Exits, model.Refused)
				}
			}
			if !declared {
				t.Errorf("%s ends refused, which its registry row does not declare", args[0])
			}
		})
	}
}
