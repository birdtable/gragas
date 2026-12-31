package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The modes of this package's helper, and the two runs the clear forgets.
const (
	clearMode     = "clear-and-be-killed"
	clearFailMode = "clear-and-fail"
	firstRun      = "run-1"
	secondRun     = "run-2"
)

// A stopsAt is a file journal that calls stop once its Forget of run is over
// and before the clear that asked for it hears so.
type stopsAt struct {
	port.FileJournal
	run  string
	stop func(err error)
}

func (s stopsAt) Forget(root model.Root, run string) error {
	err := s.FileJournal.Forget(root, run)
	if run == s.run {
		s.stop(err)
	}
	return err
}

// clearAndBeKilled clears the journal of the working folder below base, and at
// the Forget of run kills itself with the system's kill, which nothing
// catches, so no deferred call of the clear or of the lock runs. With fails,
// the planted child, it fails by itself there instead, and ends with code 1.
func clearAndBeKilled(t *testing.T, base, run string, fails bool) {
	t.Helper()
	p, root := clearWorld(t, base)
	p.FileJournal = stopsAt{p.FileJournal, run, func(err error) {
		if fails {
			t.Fatalf("planted: the child fails by itself at %s: %v", run, err)
		}
		configtest.KillSelf(t)
	}}
	got, err := coreapi.CacheClear(t.Context(), p, root, 0, nil)
	t.Logf("the clear ended with no kill at %s: %+v, %v", run, got, err)
}

// clearWorld is main's world over the folders below base, made where they are
// missing, and its working folder.
func clearWorld(t *testing.T, base string) (port.Ports, model.Root) {
	t.Helper()
	cfg := config.Config{CacheDir: filepath.Join(base, "cache"), StateDir: filepath.Join(base, "state"), ConfigDir: filepath.Join(base, "config")}
	here := filepath.Join(base, "here")
	for _, d := range []string{cfg.CacheDir, cfg.StateDir, here} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p := testWorld(t, nil, cfg)
	// main wires Steps after world; the clear sweeps the tools' cache folders through it
	p.Steps = tools(cfg, 0, nil, p.Sandbox, nil)
	return p, opened(t, p, here)
}

// wrote ends run done over the working folder with one file changed twice, so
// the journal keeps a copy for it.
func wrote(t *testing.T, p port.Ports, root model.Root, run string) {
	t.Helper()
	ch, err := p.FileJournal.Begin(root, run, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(ch.Replace("a.txt", []byte("before "+run), ""), ch.Replace("a.txt", []byte(run), ""), ch.Done()); err != nil {
		t.Fatal(err)
	}
}

// copiesBelow is the folder of copies of the one journal in base's state
// folder.
func copiesBelow(t *testing.T, base string) string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(base, "state", "*.files"))
	if err != nil || len(got) != 1 {
		t.Fatalf("the journals below %s are %q, %v; want one", base, got, err)
	}
	return filepath.Join(got[0], "copies")
}

// keptIn is the name of each run dir holds copies of.
func keptIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// runsOf is the id of each run of root's journal, from the newest.
func runsOf(t *testing.T, p port.Ports, root model.Root) []string {
	t.Helper()
	runs, err := p.FileJournal.Runs(root)
	if err != nil {
		t.Fatalf("the journal is not read: %v", err)
	}
	out := []string{}
	for _, r := range runs {
		out = append(out, r.ID)
	}
	return out
}

// TestACrashOfACacheClearLeavesTheRestToTheNext is the crash injection of
// cache clear (store.recovery.2), which keeps no run of its own: a process of
// its own clears a journal of two ended runs and is killed by the system's
// kill between the two removals, and inside the second, its line gone from
// the journal and its copies still there. The journal is then read whole, by
// the clear's own plan too, and names no run whose copies are gone; the next
// clear is not held up by the killed one's lock, ends done and leaves no run
// and no copy; and a run is written after it.
// The removal is stopped inside by a folder below the copies that nothing can
// be removed from, which the test gives back its mode before the next clear;
// a system that keeps no modes has no such folder, and that row is not run
// there.
// Risk: a journal a killed clear leaves that no command reads, or bytes of a
// run no later clear removes.
// Planted: a clear that forgets the runs its journal lists alone, a kill that
// never fell, and a child that fails by itself, at each row.
func TestACrashOfACacheClearLeavesTheRestToTheNext(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, at   string
		inside     bool
		runs, kept []string // what the kill leaves
	}{
		{"between two removals", firstRun, false, []string{secondRun}, []string{secondRun}},
		{"inside a removal", secondRun, true, []string{}, []string{secondRun}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if c.inside && !testenv.KeepsModes(t) {
				return
			}
			// seed is a journal of the two runs, and lets, which gives the
			// folder that stops a removal its mode back.
			seed := func() (base string, p port.Ports, root model.Root, lets func()) {
				base, err := filepath.EvalSymlinks(testenv.TempDir(t))
				if err != nil {
					t.Fatal(err)
				}
				p, root = clearWorld(t, base)
				wrote(t, p, root, firstRun)
				wrote(t, p, root, secondRun)
				if !c.inside {
					return base, p, root, func() {}
				}
				stuck := filepath.Join(copiesBelow(t, base), secondRun, "stuck")
				if err := os.MkdirAll(filepath.Join(stuck, "in"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(stuck, 0o500); err != nil {
					t.Fatal(err)
				}
				lets = func() {
					if err := os.Chmod(stuck, 0o700); err != nil && !errors.Is(err, fs.ErrNotExist) {
						t.Error(err)
					}
				}
				t.Cleanup(lets)
				return base, p, root, lets
			}

			failed, _, _, _ := seed()
			if code, out, err := configtest.Rerun(t.Context(), clearFailMode, failed, c.at); code != 1 || configtest.Killed(out) {
				t.Errorf("a child that failed by itself: exit %d, %v, taken for killed %v\n%s", code, err, configtest.Killed(out), out)
			}

			base, p, root, lets := seed()
			if code, out, err := configtest.Rerun(t.Context(), clearMode, base, c.at); !configtest.Killed(out) {
				t.Fatalf("the clear was not killed: exit %d, %v\n%s", code, err, out)
			}
			copies := copiesBelow(t, base)
			if runs, kept := runsOf(t, p, root), keptIn(t, copies); !slices.Equal(runs, c.runs) || !slices.Equal(kept, c.kept) {
				t.Fatalf("the kill left the runs %q and the copies of %q, want %q and %q", runs, kept, c.runs, c.kept)
			}
			if plan, err := coreapi.CacheClearPlan(t.Context(), p, root, 0); err != nil || !slices.Equal(plan.Runs, c.runs) {
				t.Errorf("the plan after the kill = %+v, %v; want the runs %q", plan, err, c.runs)
			}
			lets()

			got, err := coreapi.CacheClear(t.Context(), p, root, 0, nil)
			if err != nil || got.Word != model.Done || got.Removed != len(c.runs) {
				t.Errorf("the next clear = %+v, %v; want done with %d runs removed", got, err, len(c.runs))
			}
			if runs, kept := runsOf(t, p, root), keptIn(t, copies); len(runs) != 0 || len(kept) != 0 {
				t.Errorf("the next clear left the runs %q and the copies of %q, want none", runs, kept)
			}
			wrote(t, p, root, "run-3")
			if runs := runsOf(t, p, root); !slices.Equal(runs, []string{"run-3"}) {
				t.Errorf("a run after the clear: the journal holds %q", runs)
			}
		})
	}
}
