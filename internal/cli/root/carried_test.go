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

// carried is the refusal of a state folder a clone carries, said with
// made-up names.
func carried() error {
	return fmt.Errorf("the state folder /made/up/project/.state lies in /made/up/project: %w", port.ErrCarried)
}

// TestAStateFolderAProjectCarriesEndsRefusedAndRecordsNothing: the run lock
// refusing a state folder a clone carries ends the run refused, as a lock
// another account owns does, not failed, and nothing is written or recorded.
// Planted: claim answering ErrCarried as any other error (the run then ends
// failed, red here).
func TestAStateFolderAProjectCarriesEndsRefusedAndRecordsNothing(t *testing.T) {
	t.Parallel()
	f := world(t)
	p, _ := process(t, f, "cache", "clear", "--apply")
	p.World.Lock = refusingRunLock{err: carried()}
	code, sc := execute(t.Context(), t, p)
	said := sc.output()
	if code != exit.Refused || len(f.Wrote) != 0 || len(f.Runs) != 0 {
		t.Fatalf("exit %d, wrote %v, runs %d, want refused and nothing written or recorded; said:\n%s", code, f.Wrote, len(f.Runs), said)
	}
	if !strings.Contains(said, "the state folder /made/up/project/.state lies in /made/up/project") {
		t.Errorf("the run does not say the refusal:\n%s", said)
	}
}

// TestTheRecordersLockIsHandedTheWorkingFolder: the run lock the recorder
// takes before it begins the run's record is the lock of the working folder,
// so its state folder is judged before the record is begun there.
func TestTheRecordersLockIsHandedTheWorkingFolder(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		args []string
		want model.Root
	}{
		{"cache clear", []string{"cache", "clear", "--apply"}, "."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := world(t)
			p, _ := process(t, f, c.args...)
			var roots []model.Root
			p.World.Lock = refusingRunLock{err: carried(), roots: &roots}
			if code, sc := execute(t.Context(), t, p); code != exit.Refused {
				t.Fatalf("exit %d, want refused; said:\n%s", code, sc.output())
			}
			if !slices.Equal(roots, []model.Root{c.want}) {
				t.Errorf("the run lock was taken of %q, want [%q]", roots, c.want)
			}
		})
	}
}
