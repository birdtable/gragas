package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// rulebookAt writes a rulebook gen loads clean into a new folder, and answers
// the folder.
func rulebookAt(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for p, c := range map[string]string{
		"rulebook.yaml": realIdentity, "structure.yaml": realStructure, "language/go/rules/errors.yaml": realRules,
	} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// gragasIn runs gragas with args in-process over the adapters main wires, as
// one gragas process would, with its own world: its own Tree and its own Lock,
// so two calls contend through the disk as two processes do. It answers the
// exit code and what it said.
func gragasIn(ctx context.Context, t *testing.T, cfg config.Config, args ...string) (int, string) {
	t.Helper()
	return gragasOver(ctx, t, cfg, nil, args...)
}

// gragasOver is gragasIn, with the run's Lock seen through seen when one is
// given.
func gragasOver(ctx context.Context, t *testing.T, cfg config.Config, seen *logHolds, args ...string) (int, string) {
	t.Helper()
	var out, diag bytes.Buffer
	o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
	w := world(o, cfg)
	w.Steps = tools(cfg, 0)
	t.Cleanup(func() { _ = w.Tree.(*hostfs.Tree).Close() })
	if seen != nil {
		seen.Lock, w.Lock = w.Lock, seen
	}
	code := root.Execute(ctx, root.Process{
		Args: args, Stdout: &out, Config: cfg, Ports: ports(cfg), World: w,
		Contract: jsonschema.Embedded(w.Assets, contractSchemas),
		Readers:  coreapi.LoadReaders(w.Assets), Tiers: coreapi.LoadTiers(w.Assets),
		Diagnostics: d, History: historyFor(cfg), Remote: remoteFor(cfg),
	})
	return code, out.String() + diag.String()
}

// logHolds is a run's Lock that keeps what the run did with the log lock:
// how often it took it and let it go, and every wait for it that failed, with
// how long it had waited. The run calls its Lock from one goroutine.
type logHolds struct {
	port.Lock
	taken, released int
	failed          []string
}

func (l *logHolds) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	start := clock.Clock{}.Now()
	h, err := l.Lock.Wait(ctx, root, which)
	switch {
	case which != model.LogLock:
	case err != nil:
		l.failed = append(l.failed, fmt.Sprintf("after %v: %v", clock.Clock{}.Now().Sub(start), err))
	default:
		l.taken++
	}
	return h, err
}

func (l *logHolds) Release(h model.Hold) error {
	if h.Which == model.LogLock {
		l.released++
	}
	return l.Lock.Release(h)
}

// lockConfig is a config whose state and cache folders are new folders
// outside every root.
func lockConfig(t *testing.T) config.Config {
	t.Helper()
	base := t.TempDir()
	return config.Config{Settings: config.Defaults(), StateDir: filepath.Join(base, "state"), CacheDir: filepath.Join(base, "cache"), ConfigDir: filepath.Join(base, "config")}
}

// TestGenInTwoRootsAtOnceFinishesWhileTheLogLockIsTakenInALoop: two gen
// --apply runs in two roots, each its own process over one state folder,
// start together while a third process takes and lets go of the account's
// log lock in a loop, as a run in a third root writing its lines would. Each
// ends done, every line of its record written, and no wait for one line fails,
// so none is made up later: no run of one root waits for the other's run, and
// the log lock is held for a line, never a run, so a run takes it more than
// once and lets go of each hold. How long a whole run takes is the machine's,
// and is not judged. Planted: the recorder taking the log lock without waiting
// (no wait is seen, red here), or holding it for the run's life (it is then
// taken once, red here).
func TestGenInTwoRootsAtOnceFinishesWhileTheLogLockIsTakenInALoop(t *testing.T) {
	t.Parallel()
	cfg := lockConfig(t)
	dirs := []string{rulebookAt(t), rulebookAt(t)}

	// The third process: its own Tree and Lock over the same state folder.
	other := &hostfs.Lock{Dir: cfg.StateDir, Clock: clock.Clock{}}
	tree := newTree(t)
	third, err := tree.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	looped := make(chan int)
	// The loop holds the log lock for one tick and leaves it free for the
	// next, as the host/fs lock tests pace a holder, and stop ends either
	// wait at once. Taken again the moment it was let go, the lock would be
	// the loop's alone, as Wait tries again only every few milliseconds.
	go func() {
		n := 0
		defer func() { looped <- n }()
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			h, err := other.Wait(t.Context(), third, model.LogLock)
			if err != nil {
				t.Errorf("the loop's log lock: %v", err)
				return
			}
			n++
			select {
			case <-stop:
			case <-tick.C:
			}
			if err := other.Release(h); err != nil {
				t.Errorf("the loop's release: %v", err)
				return
			}
			select {
			case <-stop:
				return
			case <-tick.C:
			}
		}
	}()

	type ended struct {
		code int
		said string
		log  logHolds
	}
	got := make([]ended, len(dirs))
	var wg sync.WaitGroup
	for i, dir := range dirs {
		wg.Go(func() {
			got[i].code, got[i].said = gragasOver(t.Context(), t, cfg, &got[i].log, "-C", dir, "gen", "--apply")
		})
	}
	wg.Wait()
	close(stop)
	if n := <-looped; n == 0 {
		t.Error("the loop never took the log lock: the test checks nothing")
	}
	for i, e := range got {
		if e.code != exit.Done {
			t.Errorf("the run in root %d ended %d; said:\n%s", i, e.code, e.said)
		}
		if strings.Contains(e.said, "not written to") {
			t.Errorf("the run in root %d lost a line of its record; said:\n%s", i, e.said)
		}
		if len(e.log.failed) != 0 {
			t.Errorf("the run in root %d had waits for the log lock fail: %q", i, e.log.failed)
		}
		if e.log.taken < 2 || e.log.released != e.log.taken {
			t.Errorf("the run in root %d took the log lock %d times and let it go %d times; want it taken for each line and let go each time", i, e.log.taken, e.log.released)
		}
		if _, err := os.Stat(filepath.Join(dirs[i], "rules.json")); err != nil {
			t.Errorf("the run in root %d wrote no rules.json: %v; said:\n%s", i, err, e.said)
		}
	}
}

// TestASecondWritingRunInOneRootIsBusyAndAnApplyRunTakesItsRootLock: while
// one process holds a root's run lock, gen --apply in that root, a second
// process, ends busy and writes nothing; with the run lock let go, the same
// run ends done. cache clear --apply, whose recorder holds the run lock of
// the working folder, takes that root's root lock under it and ends done,
// not blocked on its own hold. Planted:
// the host naming the run lock as the root lock (cache clear then ends busy
// on its own hold, red here).
func TestASecondWritingRunInOneRootIsBusyAndAnApplyRunTakesItsRootLock(t *testing.T) {
	t.Parallel()
	cfg := lockConfig(t)
	dir := rulebookAt(t)
	first := &hostfs.Lock{Dir: cfg.StateDir, Clock: clock.Clock{}}
	tree := newTree(t)
	r, err := tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	h, err := first.Take(t.Context(), r, model.RunLock)
	if err != nil {
		t.Fatal(err)
	}
	code, said := gragasIn(t.Context(), t, cfg, "-C", dir, "gen", "--apply")
	if code != exit.Busy {
		t.Errorf("a second writing run in the root ended %d, want busy; said:\n%s", code, said)
	}
	if _, err := os.Stat(filepath.Join(dir, "rules.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the busy run wrote rules.json: %v", err)
	}
	if err := first.Release(h); err != nil {
		t.Fatal(err)
	}
	if code, said := gragasIn(t.Context(), t, cfg, "-C", dir, "gen", "--apply"); code != exit.Done {
		t.Errorf("the run with the run lock free ended %d, want done; said:\n%s", code, said)
	}
	// cache clear --apply takes the root lock of the root the recorder holds
	// the run lock of, in the one process, through the one Lock.
	if code, said := gragasIn(t.Context(), t, cfg, "cache", "clear", "--apply"); code != exit.Done {
		t.Errorf("cache clear --apply ended %d, want done; said:\n%s", code, said)
	}
}
