package main

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// plantOpenRun writes, into the state folder at state, the file journal of an
// open run r0 of root as a clone that carries the folder could write it: a
// kept copy of rules/b.yaml and of hook.sh, each holding planted bytes, with
// the files now holding others. The journal is written by the host's own
// FileJournal over a folder outside the root, then copied to state, so the
// adapter's own judgement of state plays no part in the planting.
func plantOpenRun(t *testing.T, root model.Root, dir, state string) {
	t.Helper()
	for p, c := range map[string]string{"rules/b.yaml": "status: planted\n", "hook.sh": "planted\n"} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(c), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	plantOpen(t, root, dir, state, func(c port.FileChange) error {
		if err := c.Replace("rules/b.yaml", []byte("status: active\n"), ""); err != nil {
			return err
		}
		return c.Replace("hook.sh", []byte("other\n"), "")
	})
}

// plantOpen begins the run r0 of root in a state folder of its own, over a
// Tree of its own, lets write change the root, and copies the folder, the
// run still open, to state. The run is then ended in the folder it was made
// in, so the copy holds the only open run, with no lock held on it. The held
// lock file is copied as an empty one: Windows lets no one read it, and a lock
// is the system's, not the file's bytes.
func plantOpen(t *testing.T, root model.Root, dir, state string, write func(port.FileChange) error) {
	t.Helper()
	elsewhere := filepath.Join(testenv.TempDir(t), "state")
	tree := planter(t, dir)
	defer func() {
		if err := tree.Close(); err != nil {
			t.Error(err)
		}
	}()
	c, err := hostfs.FileJournal{Tree: tree, Dir: elsewhere}.Begin(root, "r0", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Deferred, so a failed step ends the run too: it holds the lock, and
	// Windows removes no folder with that file open.
	defer func() {
		if err := c.Done(); err != nil {
			t.Error(err)
		}
	}()
	if err := write(c); err != nil {
		t.Fatal(err)
	}
	for _, e := range repotest.List(t, elsewhere, "") {
		from := filepath.Join(elsewhere, filepath.FromSlash(e.Path))
		to := filepath.Join(state, filepath.FromSlash(e.Path))
		if e.Dir {
			if err := os.MkdirAll(to, 0o700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var b []byte
		if filepath.Base(from) != "lock" {
			if b, err = os.ReadFile(from); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(to, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// planter is a Tree of the planting's own with the folder at dir opened.
func planter(t *testing.T, dir string) *hostfs.Tree {
	t.Helper()
	tree := newTree(t)
	if _, err := tree.Open(dir); err != nil {
		t.Fatal(err)
	}
	return tree
}

// TestAStateFolderInsideTheRootIsRefusedBeforeItsOpenRunIsRolledBack:
// the state folder lies
// in the root a run writes, and holds an open run the clone planted. The next
// --apply in that root, over the adapters world wires, must end before it
// reads that journal or writes anything, with ErrCarried, and leave the root
// byte for byte as it was. Without the judgement the run rolls the planted
// run back on its own: rules/b.yaml takes the planted bytes and hook.sh is
// made. The control is the same root with the state folder beside it, which
// ends done.
func TestAStateFolderInsideTheRootIsRefusedBeforeItsOpenRunIsRolledBack(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, inside bool) (apply.Outcome, map[string]string, map[string]string) {
		t.Helper()
		base := testenv.TempDir(t)
		dir := filepath.Join(base, "root")
		if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o750); err != nil {
			t.Fatal(err)
		}
		for p, c := range map[string]string{"rules/a.yaml": "status: active\n", "rules/b.yaml": "status: active\n"} {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(c), 0o640); err != nil {
				t.Fatal(err)
			}
		}
		state := filepath.Join(base, "state")
		if inside {
			state = filepath.Join(dir, ".state")
		}
		p := testWorld(t, nil, config.Config{StateDir: state})
		root := opened(t, p, dir)
		if inside {
			plantOpenRun(t, root, dir, state)
		}
		before := onDisk(t, dir)
		o := apply.Run(t.Context(), p, root, apply.Spec{
			Command: "gragas test --apply", Engine: "v0.0.0-test", Run: "run-1",
			Scope: []string{"rules/*.yaml"},
			Plan: func(context.Context) (model.Plan, error) {
				return model.Plan{Delta: model.Delta{Changes: []model.Change{{Entity: "rule:a", Field: "status", Before: "active", After: "retired"}}}}, nil
			},
			Render: func(model.Delta) ([]model.Target, error) {
				return []model.Target{{Path: "rules/a.yaml", Before: apply.DigestBytes([]byte("status: active\n")), Data: []byte("status: retired\n")}}, nil
			},
		})
		return o, before, onDisk(t, dir)
	}

	o, before, after := run(t, true)
	if !maps.Equal(after, before) {
		t.Errorf("the root after\n %q\nwant it byte for byte as before\n %q", after, before)
	}
	if o.Word == model.Done || !errors.Is(o.Cause, port.ErrCarried) {
		t.Errorf("ended %q, cause %v; want a refusal matching ErrCarried", o.Word, o.Cause)
	}

	t.Run("the control, with the state folder beside the root, ends done", func(t *testing.T) {
		t.Parallel()
		o, _, after := run(t, false)
		if o.Word != model.Done || after["rules/a.yaml"] == "" {
			t.Fatalf("ended %q, cause %v, root %q", o.Word, o.Cause, after)
		}
	})
}

// TestTheRecordersLockRefusesAStateFolderTheWorkingFolderCarries:
// the run lock world's Lock takes, which the run recorder takes in the state
// folder before it begins the run's record, judges that folder against the
// folders a clone carries, so a state folder in the working folder (this
// package's own, inside the repository) is refused matching ErrCarried and
// never made. Planted: world leaving the Lock's Roots unset (the folder is
// then made in the working folder, red here).
func TestTheRecordersLockRefusesAStateFolderTheWorkingFolderCarries(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{StateDir: filepath.Join(wd, ".state-2068-never-made")}
	t.Cleanup(func() {
		// Made only when the row is red: put back what the take made.
		entries, _ := os.ReadDir(cfg.StateDir)
		for _, e := range entries {
			_ = os.Remove(filepath.Join(cfg.StateDir, e.Name()))
		}
		_ = os.Remove(cfg.StateDir)
	})
	p := testWorld(t, nil, cfg)
	root := opened(t, p, testenv.TempDir(t))
	h, err := p.Lock.Take(t.Context(), root, model.RunLock)
	if err == nil {
		t.Error("the run lock in the working folder is no error")
		if err := p.Lock.Release(h); err != nil {
			t.Error(err)
		}
	} else if !errors.Is(err, port.ErrCarried) {
		t.Errorf("the run lock in the working folder = %v, want ErrCarried", err)
	}
	if _, err := os.Lstat(cfg.StateDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the state folder in the working folder is there after the refusal: %v", err)
	}
}

// inCache is a config whose state folder a variable moved into its cache
// folder, which is there and lies outside the working folder.
func inCache(t *testing.T) config.Config {
	t.Helper()
	cache := testenv.TempDir(t)
	return config.Config{StateDir: filepath.Join(cache, "state"), CacheDir: cache}
}

// TestAStateFolderInTheCacheIsRefusedByBothLocks: the cache
// folder, where every rulebook a run fetches is kept, is one of the folders
// a moved state folder is held apart from, so the recorder's run lock and
// apply's root lock refuse a state folder there, matching ErrCarried, and
// make nothing. Planted: carriedRoots leaving the cache out (both takes are
// then no error and the state folder is made in the cache, red here).
func TestAStateFolderInTheCacheIsRefusedByBothLocks(t *testing.T) {
	t.Parallel()
	cfg := inCache(t)
	p := testWorld(t, nil, cfg)
	root := opened(t, p, testenv.TempDir(t))
	refusedRun(t, p, root, "in the cache")
	if h, err := p.Lock.Take(t.Context(), root, model.RootLock); !errors.Is(err, port.ErrCarried) {
		t.Errorf("the lock in the cache = %v, want ErrCarried", err)
		if err == nil {
			_ = p.Lock.Release(h)
		}
	}
	if _, err := os.Lstat(cfg.StateDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the state folder in the cache is there after the refusals: %v", err)
	}
}

// TestAStateFolderWhereTheCacheWillBeIsRefusedBeforeEitherIsMade:
// a cache folder no run has made yet is held
// apart by its name, so a state folder in its place is refused by both locks,
// matching ErrCarried, and neither the state folder nor the cache is made; a
// state folder elsewhere is still taken with the cache missing. Planted:
// carriedRoots skipping a missing cache, as it did (the run lock then takes
// and makes the state folder there, red here).
func TestAStateFolderWhereTheCacheWillBeIsRefusedBeforeEitherIsMade(t *testing.T) {
	t.Parallel()
	cache := filepath.Join(testenv.TempDir(t), "cache")
	cfg := config.Config{StateDir: filepath.Join(cache, "releases", "evil", "state"), CacheDir: cache}
	p := testWorld(t, nil, cfg)
	root := opened(t, p, testenv.TempDir(t))
	refusedRun(t, p, root, "where the cache will be")
	if h, err := p.Lock.Take(t.Context(), root, model.RootLock); !errors.Is(err, port.ErrCarried) {
		t.Errorf("the lock where the cache will be = %v, want ErrCarried", err)
		if err == nil {
			_ = p.Lock.Release(h)
		}
	}
	if _, err := os.Lstat(cache); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the cache folder is there after the refusals: %v", err)
	}
	clear := testWorld(t, nil, config.Config{StateDir: filepath.Join(testenv.TempDir(t), "state"), CacheDir: cache})
	h, err := clear.Lock.Take(t.Context(), opened(t, clear, testenv.TempDir(t)), model.RunLock)
	if err != nil {
		t.Fatalf("the run lock outside a missing cache = %v, want it taken", err)
	}
	if err := clear.Lock.Release(h); err != nil {
		t.Error(err)
	}
}

// refusedRun takes p's run lock of root and fails unless it is refused
// matching ErrCarried, where says where the state folder is.
func refusedRun(t *testing.T, p port.Ports, root model.Root, where string) {
	t.Helper()
	if h, err := p.Lock.Take(t.Context(), root, model.RunLock); !errors.Is(err, port.ErrCarried) {
		t.Errorf("the run lock %s = %v, want ErrCarried", where, err)
		if err == nil {
			_ = p.Lock.Release(h)
		}
	}
}

// TestCacheListRefusesAStateFolderTheCacheCarries: cache
// list over the adapters world wires, asked for the working folder's runs,
// asks the FileJournal for them before it lists a file of the state kind, so
// a state folder in the cache holding a planted open run ends the listing
// matching ErrCarried, and the run is counted nowhere. Planted: fill listing
// the state kind's files with no runs asked first (the listing then counts
// the planted journal's files and ends with no error, red here).
func TestCacheListRefusesAStateFolderTheCacheCarries(t *testing.T) {
	t.Parallel()
	cfg := inCache(t)
	p := testWorld(t, nil, cfg)
	dir := testenv.TempDir(t)
	root := opened(t, p, dir)
	plantOpen(t, root, dir, cfg.StateDir, func(port.FileChange) error { return nil })
	ask := coreapi.CacheAsk{Root: root}
	for _, k := range config.CacheKinds() {
		dir := cfg.StateDir
		if k.Place == config.InCache {
			dir = cfg.CacheDir
		}
		ask.Kinds = append(ask.Kinds, coreapi.CacheKind{Name: k.Name, Holds: k.Holds, Dir: dir, Names: k.Names, Journal: k.Journal, Built: k.Built, Nested: k.Nested})
	}
	got, err := coreapi.CacheList(t.Context(), p, ask)
	if !errors.Is(err, port.ErrCarried) {
		t.Errorf("cache list = %+v, %v; want ErrCarried", got, err)
	}
}

// TestAHomeVariableNamingAProjectIsNoAccountsOwnFolder:
// the home main judges the account's own state folder by
// is the one the system records, never the HOME variable, so with HOME naming
// a project and the state folder following it there, world's run lock and
// root lock both refuse it, matching ErrCarried, and make nothing. It sets HOME, so
// it is not parallel. Planted: os.UserHomeDir, which reads HOME, in place of
// config.SystemHome at the stateRoots call in main (that lock then takes,
// red here).
func TestAHomeVariableNamingAProjectIsNoAccountsOwnFolder(t *testing.T) {
	project := testenv.TempDir(t)
	t.Setenv(config.HomeVar, project)
	cfg := config.FromEnv(func(k string) string {
		if k == config.HomeVar {
			return project
		}
		return ""
	})
	if cfg.StateDir == "" {
		t.Fatalf("no state folder under %s", project)
	}
	p := testWorld(t, nil, cfg)
	root := opened(t, p, project)
	refusedRun(t, p, root, "in a state folder HOME moved into a project")
	if h, err := p.Lock.Take(t.Context(), root, model.RootLock); !errors.Is(err, port.ErrCarried) {
		t.Errorf("the lock in a state folder HOME moved into a project = %v, want ErrCarried", err)
		if err == nil {
			_ = p.Lock.Release(h)
		}
	}
	if _, err := os.Lstat(cfg.StateDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the state folder is there after the refusals: %v", err)
	}
}

// TestTheAccountsOwnStateFolderIsNotHeldAgainstTheWorkingFolder:
// the state folder the system's home gives, with no variable moving it,
// is not judged by the file journal or the locks, so a run whose working folder is
// that home, here this package's folder inside the repository, is no
// refusal; one a variable moved under the same home is judged and refused.
// The approvals keep their roots. Planted: stateRoots answering roots for
// the account's own folder (the first row is then red).
func TestTheAccountsOwnStateFolderIsNotHeldAgainstTheWorkingFolder(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := func() (string, error) { return wd, nil }
	own := config.FromEnv(func(k string) string {
		if k == config.HomeVar {
			return wd
		}
		return ""
	})
	if own.StateDir == "" {
		t.Fatalf("no state folder under %s", wd)
	}
	// Each Tree is closed before the test's folders are removed: Windows
	// refuses to remove a folder held open (hostfs.Tree.Close). The temporary
	// folder is made first, so its removal, a cleanup, runs after the closes.
	dir := testenv.TempDir(t)
	roots := carriedRoots(newTree(t), own.CacheDir, false)
	if got := stateRoots(own, home, roots); got != nil {
		t.Errorf("the account's own state folder %s is judged", own.StateDir)
	}
	moved := own
	moved.StateDir = filepath.Join(wd, ".state-2122-never-made")
	judged := stateRoots(moved, home, roots)
	if judged == nil {
		t.Fatalf("a moved state folder %s is not judged", moved.StateDir)
	}
	tree := newTree(t)
	root, err := tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l := &hostfs.Lock{Dir: moved.StateDir, Clock: clock.Clock{}, Roots: judged}
	if h, err := l.Take(t.Context(), root, model.RunLock); !errors.Is(err, port.ErrCarried) {
		t.Errorf("the run lock in a moved state folder in the working folder = %v, want ErrCarried", err)
		if err == nil {
			_ = l.Release(h)
		}
		entries, _ := os.ReadDir(moved.StateDir)
		for _, e := range entries {
			_ = os.Remove(filepath.Join(moved.StateDir, e.Name()))
		}
		_ = os.Remove(moved.StateDir)
	}
}

// TestANamedProjectKeepsTheFolderTypedInAsARootOfAMovedStateFolder: a run that
// names another folder refuses a state folder a variable moved into the folder
// the person stands in, or into the named one; the account's own state folder
// is not held against either. Planted: carriedRoots leaving out the folder the
// person stands in (the first row is then red).
func TestANamedProjectKeepsTheFolderTypedInAsARootOfAMovedStateFolder(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := func() (string, error) { return wd, nil }
	own := config.FromEnv(func(k string) string {
		if k == config.HomeVar {
			return wd
		}
		return ""
	})
	named := testenv.TempDir(t)
	tree := newTree(t)
	if err := tree.Stand(named); err != nil {
		t.Fatal(err)
	}
	root, err := tree.Open("")
	if err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]string{
		"in the folder typed in": filepath.Join(wd, ".state-2892-never-made"),
		"in the named project":   filepath.Join(named, "state"),
	} {
		moved := own
		moved.StateDir = dir
		judged := stateRoots(moved, home, carriedRoots(tree, "", !moved.DefaultState(home)))
		l := &hostfs.Lock{Dir: dir, Clock: clock.Clock{}, Roots: judged}
		if h, err := l.Take(t.Context(), root, model.RunLock); !errors.Is(err, port.ErrCarried) {
			t.Errorf("%s: the run lock = %v, want ErrCarried", name, err)
			if err == nil {
				_ = l.Release(h)
			}
		}
	}
	typed, err := tree.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	got, err := carriedRoots(tree, "", !own.DefaultState(home))()
	if err != nil || slices.Contains(got, string(typed)) {
		t.Errorf("the account's own state folder is held against %v (%v), want the named folder alone", got, err)
	}
}
