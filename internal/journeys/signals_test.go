package journeys

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/lock"
	testenv "github.com/birdtable/go-testkit"
)

// approverWaits is a rulebook that holds two locked plugins and a machine that
// approved the first, its state folder's root lock held by the test as another
// approver would hold it: an approve of the second waits on that lock, for as
// long as it is held, until the run's context ends. The first approval is what
// makes the lock's file, named by the state folder's digest, so the test takes
// the lock the run will wait on by finding it, not by naming it. It answers
// the folder to run in, the variables of the machine, the state folder, the
// approve to run, and the approvals record as it stands.
func approverWaits(t *testing.T) (dir string, env map[string]string, state string, args []string, record []byte) {
	t.Helper()
	dir, ds := pluginRulebook(t,
		lockRow{name: "lint-a", version: "1.0.0", source: "../lint-a"},
		lockRow{name: "lint-b", version: "1.0.0", source: "../lint-b"})
	env, state = folders(t)
	if r := run(t, dir, env, "plugin", "approve", "lint-a@1.0.0", "--digest", ds["lint-a@1.0.0"], "--apply"); r.code != 0 {
		t.Fatalf("the first approval ended %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	locks, err := filepath.Glob(filepath.Join(state, "*.root.lock"))
	if err != nil || len(locks) != 1 {
		t.Fatalf("the state folder's root locks are %v (%v); want the one the first approval took", locks, err)
	}
	other, err := lock.Take(locks[0], "")
	if err != nil {
		t.Fatalf("the state folder's root lock could not be held: %v", err)
	}
	t.Cleanup(func() { _ = other.Release() })
	record, err = os.ReadFile(filepath.Join(state, "approvals.json"))
	if err != nil {
		t.Fatal(err)
	}
	return dir, env, state, []string{"plugin", "approve", "lint-b@1.0.0", "--digest", ds["lint-b@1.0.0"], "--apply", "--plain"}, record
}

// signalWait bounds one signal journey from the run's start to its end.
const signalWait = 30 * time.Second

// TestAnInterruptStopsTheRunCleanly: the system's interrupt (go-proc's
// Running.Interrupt: SIGINT on Unix, a break on Windows), sent once the run
// holds the lock, stops it through its context: it ends on failed, says it
// heard the signal, exits 1, and leaves the lock free and the approvals record
// as it was (go.concurrency.4). Risk: a run that dies on the signal with a
// torn record or a held lock, which no in-process test can send.
func TestAnInterruptStopsTheRunCleanly(t *testing.T) {
	t.Parallel()
	stoppedBy(t, (*testenv.Running).Interrupt)
}

// TestATerminateStopsTheRunCleanly: SIGTERM (go-proc's Running.Terminate),
// sent once the run holds the lock, stops it as the interrupt does: the kit
// cancels the run's context on either. A system with no SIGTERM,
// Windows, answers Terminate with errors.ErrUnsupported and the test sends the
// interrupt instead, on that answer and not on the system's name: a skip is
// the kit's (testenv.Link, testenv.Modes), never t.Skip (tests.admission.5).
// Risk: a run that dies on SIGTERM with a torn record or a held lock, as a
// service manager's stop would leave it.
func TestATerminateStopsTheRunCleanly(t *testing.T) {
	t.Parallel()
	stoppedBy(t, (*testenv.Running).Terminate)
}

// stoppedBy starts an approve that waits on another approver (approverWaits),
// waits until the run holds gragas.lock, ends it with send, and holds the run
// to the stop the journeys above describe. The run holds gragas.lock only
// once it listens for the signal, and ends only through its context while the
// other approver holds on, so the signal lands in the wait on every run,
// however loaded the host. A send that is errors.ErrUnsupported is made with
// the interrupt.
func stoppedBy(t *testing.T, send func(*testenv.Running) error) {
	t.Helper()
	dir, env, state, args, record := approverWaits(t)
	// The program is built before the deadline starts: signalWait bounds the
	// run, from its start to its end, and not the compile, which a loaded
	// machine stretches. Path compiles on first use, so the
	// Start below finds it built, or reports the failed build in its error.
	bin := testenv.Build("cmd/gragas")
	_ = bin.Path()
	set := placed(map[string]string{"COLUMNS": "80", "GRAGAS_SHELL": "posix", stateKey: env[stateKey], cacheKey: env[cacheKey]})
	var kv []string
	for _, k := range slices.Sorted(maps.Keys(set)) {
		kv = append(kv, k+"="+set[k])
	}
	ctx, cancel := context.WithTimeout(t.Context(), signalWait)
	defer cancel()
	run, err := bin.Dir(dir).Env(kv...).Start(ctx, args...)
	if err != nil {
		t.Fatal(err)
	}
	// A run that never takes the lock, or never stops on the signal, is
	// killed at the deadline, so the test fails in its own words and not on the
	// package's timeout.
	stuck := time.AfterFunc(signalWait, func() { _ = run.Kill() })
	defer stuck.Stop()
	held := filepath.Join(state, "gragas.lock")
	for {
		// The run writes its note beside the lock only once it holds the lock
		// (host/fs's Lock.Take), so the note's presence is the hold. A Take of
		// this test's own could land between the run's create and its flock and
		// make the run exit busy, so none is made before the signal.
		if _, err := os.Stat(held + ".holder"); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the run never held the lock within %s", signalWait)
		case <-time.After(2 * time.Millisecond):
		}
	}
	err = send(run)
	if errors.Is(err, errors.ErrUnsupported) {
		// No SIGTERM here (Windows): the run is still held and untouched, and
		// the interrupt this system has ends it, so the stop below is measured.
		err = run.Interrupt()
	}
	if err != nil {
		t.Fatal(err)
	}
	heard := false
	for sc := bufio.NewScanner(run.Stderr()); sc.Scan(); {
		if strings.Contains(sc.Text(), "stopping on a signal") {
			heard = true
			break
		}
	}
	res := run.Wait()
	all := res.Out()
	if !heard {
		t.Fatalf("the run never said it heard the signal\n%s", all)
	}
	if res.Code != 1 {
		t.Fatalf("ended %d, want exit 1 (killed at %s: a code of -1)\n%s", res.Code, signalWait, all)
	}
	if !strings.Contains(all, "failed     the plugin could not be approved") {
		t.Errorf("the run did not end on failed, saying the approval was not made:\n%s", all)
	}
	l, err := lock.Take(held, held+".holder")
	if err != nil {
		t.Errorf("gragas.lock is still held after the run: %v", err)
	} else {
		_ = l.Release()
	}
	if got, err := os.ReadFile(filepath.Join(state, "approvals.json")); err != nil || !bytes.Equal(got, record) {
		t.Errorf("the approvals record changed under a stopped run (%v):\n%s\nwas\n%s", err, got, record)
	}
}
