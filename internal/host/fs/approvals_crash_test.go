package fs_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// approveAndBeKilled is the helper's approve-and-be-killed <state> <step>: it
// approves standin 2 on the machine whose state folder is state, and at step
// of the record's write kills itself with the system's kill, which nothing
// catches, so no deferred call of the write or of the lock runs.
func approveAndBeKilled(t *testing.T, state, step string) {
	t.Helper()
	w := hostfs.WithStep(hostfs.Writer{Tree: newTree(t)}, func(at string) {
		if at != step {
			return
		}
		self, err := os.FindProcess(os.Getpid())
		if err != nil {
			t.Fatal(err)
		}
		if err := self.Kill(); err != nil {
			t.Fatal(err)
		}
		<-t.Context().Done() // the kill ends the process here
	})
	err := hostfs.NewApprovalsOfNoClone(w, lockInstant(), state, nil).Approve(t.Context(), standin(2))
	t.Logf("the approve ended with no kill at %q: %v", step, err)
}

// aside are the files a write of the record left beside it in the state
// folder of m.
func (m machine) aside(t *testing.T) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(m.dir, ".approvals.json.*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// recordOrNone is the record's bytes, nil when there is none.
func (m machine) recordOrNone(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(m.record())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return b
}

// TestACrashInAnApproveLeavesTheOldRecordOrTheNew is the crash
// injection of Trust.Approve (store.recovery.2), which gate/crash.json names
// for plugin approve: a process of its own approves
// and is killed by the system's kill once the file aside is made and empty,
// once it is written whole, and once the rename is done, over a record and on a
// machine with none. The record is then byte for byte the old one before the
// rename and the new one after it, never a part of either; the file aside
// shows the kill fell where it is named; and the next run is not held up by
// the killed run's lock or its file aside, and approves over them.
// Risk: a record torn by a kill, which every later run refuses, or one that
// answers yes for an approval no run finished.
// Planted: Approve writing the record in place (os.WriteFile), and a kill
// that never fell.
func TestACrashInAnApproveLeavesTheOldRecordOrTheNew(t *testing.T) {
	t.Parallel()
	for _, seeded := range []bool{true, false} {
		seed := func(t *testing.T) machine {
			t.Helper()
			m := newMachine(t)
			if seeded {
				if err := m.trust(t).Approve(t.Context(), standin(1)); err != nil {
					t.Fatal(err)
				}
			}
			return m
		}
		for _, tc := range []struct {
			step  string
			moved bool // the rename is done
		}{{"temp", false}, {"written", false}, {"placed", true}} {
			name := tc.step + " over no record"
			if seeded {
				name = tc.step + " over a record"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				whole := seed(t)
				before := whole.recordOrNone(t)
				if err := whole.trust(t).Approve(t.Context(), standin(2)); err != nil {
					t.Fatal(err)
				}
				want := before
				if tc.moved {
					want = whole.recordOrNone(t)
				}

				m := seed(t)
				if code, out, err := configtest.Rerun(t.Context(), approveMode, m.dir, tc.step); code == 0 {
					t.Fatalf("the approve was not killed: exit %d, %v\n%s", code, err, out)
				}
				if got := m.recordOrNone(t); !bytes.Equal(got, want) || (got == nil) != (want == nil) {
					t.Errorf("killed at %q, the record is %q (there is one: %v), want %q (%v)", tc.step, got, got != nil, want, want != nil)
				}
				m.killedAt(t, tc.step)

				next := m.trust(t)
				next.OnWaiting(func() { t.Error("the next approve waits for the killed run's lock") })
				if err := next.Approve(t.Context(), standin(3)); err != nil {
					t.Fatalf("the next approve: %v", err)
				}
				for i, yes := range map[int]bool{1: seeded, 2: tc.moved, 3: true} {
					if ok, err := next.Approved(t.Context(), contracttest.DigestOf(i)); ok != yes || err != nil {
						t.Errorf("approval %d after the next approve = %v, %v, want %v", i, ok, err, yes)
					}
				}
			})
		}
	}
}

// killedAt holds the file aside to the step the run was killed at: made and
// empty at temp, whole at written, and gone at placed.
func (m machine) killedAt(t *testing.T, step string) {
	t.Helper()
	left := m.aside(t)
	if step == "placed" {
		if len(left) != 0 {
			t.Errorf("killed at %q, the write left %q aside, want none", step, left)
		}
		return
	}
	if len(left) != 1 {
		t.Fatalf("killed at %q, the write left %q aside, want one file", step, left)
	}
	b, err := os.ReadFile(left[0])
	if err != nil {
		t.Fatal(err)
	}
	if whole := strings.Contains(string(b), string(contracttest.DigestOf(2))) && strings.HasSuffix(strings.TrimSpace(string(b)), "}"); whole != (step == "written") || (step == "temp" && len(b) != 0) {
		t.Errorf("killed at %q, the file aside holds %q", step, b)
	}
}
