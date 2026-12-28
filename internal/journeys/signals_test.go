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

	configtest "github.com/birdtable/gragas/internal/config/testing"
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
// says it waits on another approver's lock, stops it through its context in
// that wait: it ends on failed, says it
// heard the signal, exits 1, and leaves the lock free and the approvals record
// as it was (go.concurrency.4). Risk: a run that dies on the signal with a
// torn record or a held lock, which no in-process test can send.
func TestAnInterruptStopsTheRunCleanly(t *testing.T) {
	t.Parallel()
	stoppedBy(t, (*testenv.Running).Interrupt)
}

// TestATerminateStopsTheRunCleanly: SIGTERM (go-proc's Running.Terminate),
// sent once the run says it waits, stops it as the interrupt does: the kit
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

// waitingSaid is what an approve says on standard error once it finds the
// state folder's lock held by another run, before it waits for it.
const waitingSaid = "waiting: another gragas run holds the lock on the state folder"

// stoppedBy starts an approve that waits on another approver (approverWaits),
// reads its standard error until it says it waits (waitingSaid), ends it with
// send, and holds the run to the stop the journeys above describe. The run
// says it waits only after it holds gragas.lock and listens for the signal,
// and the other approver holds on until the test ends, so the signal is
// sent after the last step before the wait, on every run however loaded the
// host; the trust: wrap of the failure shows the stop came from that wait. A
// wait deaf to the context is killed at signalWait and fails the test. A send
// that is errors.ErrUnsupported is made with the interrupt.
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
	onRunnerAlone(t, configtest.Inherited(), args)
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
	// The run says it waits only once it has found the state folder's lock
	// held by the other approver, the last step before the wait itself, so
	// the signal is sent into the wait and nowhere before it.
	sc := bufio.NewScanner(run.Stderr())
	var before []string
	for !slices.ContainsFunc(before, func(l string) bool { return strings.Contains(l, waitingSaid) }) {
		if !sc.Scan() {
			t.Fatalf("the run ended, or was killed at %s, before it said it waits on the other approver:\n%s", signalWait, strings.Join(before, "\n"))
		}
		before = append(before, sc.Text())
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
	for sc.Scan() {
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
	// The trust: wrap is the wait's own (host/fs's Approvals.change): a stop
	// from any read of the context before it carries none.
	if !strings.Contains(all, "failed     the plugin could not be approved: trust: ") {
		t.Errorf("the run did not end on failed in the wait for the other approver's lock:\n%s", all)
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
