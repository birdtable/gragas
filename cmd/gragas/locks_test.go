package main

import (
	"bytes"
	"context"
	"errors"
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
	var out, diag bytes.Buffer
	o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
	w := world(o, cfg)
	w.Steps = tools(cfg, 0)
	t.Cleanup(func() { _ = w.Tree.(*hostfs.Tree).Close() })
	code := root.Execute(ctx, root.Process{
		Args: args, Stdout: &out, Config: cfg, Ports: ports(cfg), World: w,
		Contract: jsonschema.Embedded(w.Assets, contractSchemas),
		Readers:  coreapi.LoadReaders(w.Assets), Tiers: coreapi.LoadTiers(w.Assets),
		Diagnostics: d, History: historyFor(cfg), Remote: remoteFor(cfg),
	})
	return code, out.String() + diag.String()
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
// ends done within the wait for one line of the run log, every line of its
// record written, with no retry: no
// run of one root waits for the other's run, and the log lock is held for a
// line, never a run. Planted: the recorder taking the
// log lock without waiting (one run then ends busy on a held line, red here),
// or holding it for the run's life (the loop then waits out the run).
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
		took time.Duration
	}
	got := make([]ended, len(dirs))
	var wg sync.WaitGroup
	for i, dir := range dirs {
		wg.Go(func() {
			start := clock.Clock{}.Now()
			code, said := gragasIn(t.Context(), t, cfg, "-C", dir, "gen", "--apply")
			got[i] = ended{code, said, clock.Clock{}.Now().Sub(start)}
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
		if strings.Contains(e.said, "was not written to") {
			t.Errorf("the run in root %d lost a line of its record; said:\n%s", i, e.said)
		}
		if e.took >= root.LogWait {
			t.Errorf("the run in root %d took %v, not within the log's wait of %v", i, e.took, root.LogWait)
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
