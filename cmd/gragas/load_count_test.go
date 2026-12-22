package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/host/toml"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// loads counts the loads that reach a store, by what each was asked to load.
type loads struct {
	// rulebook are loads of a rulebook's files, standing of the rows its
	// standing is read over, which hold rules and no rulebook's identity, and
	// other of anything else.
	rulebook, standing, other int
}

type countedByKind struct {
	port.Store
	mu     *sync.Mutex
	counts *loads
}

func (s countedByKind) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	has := func(table string) bool {
		return slices.ContainsFunc(files, func(f model.StoreFile) bool { return f.Name == contract.TableFiles()[table] })
	}
	s.mu.Lock()
	switch {
	case has("rulebook"):
		s.counts.rulebook++
	case has("rules"):
		s.counts.standing++
	default:
		s.counts.other++
	}
	s.mu.Unlock()
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// loadsOf runs one command in dir over the adapters main wires and answers what
// it loaded, with what it said.
func loadsOf(t *testing.T, cfg config.Config, dir string, args ...string) (loads, int, string) {
	t.Helper()
	counts := &loads{}
	code, said := ranOver(t.Context(), t, cfg, dir, countedByKind{Store: hoststore.New(contract.TableFiles(), nil), mu: &sync.Mutex{}, counts: counts}, args...)
	return *counts, code, said
}

// ranOver runs one command in dir as main does, over its adapters, with the
// store beneath as the one that loads.
func ranOver(ctx context.Context, t *testing.T, cfg config.Config, dir string, beneath port.Store, args ...string) (int, string) {
	t.Helper()
	var out, diag bytes.Buffer
	o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
	w := world(o, cfg)
	w.Steps = tools(cfg, 0)
	host := w.Tree.(*hostfs.Tree)
	t.Cleanup(func() { _ = host.Close() })
	w.Tree = inFolder{Tree: w.Tree, dir: dir}
	w.Store = hoststore.Once(beneath)
	code := runTree(ctx, root.Process{
		Args: args, Stdout: &out, Config: cfg, Runs: hostfs.Runs{}, TOML: toml.Reader{}, World: w,
		Contract: jsonschema.Embedded(w.Assets, contractSchemas),
		Readers:  coreapi.LoadReaders(w.Assets), Tiers: coreapi.LoadTiers(w.Assets),
		Diagnostics: d, History: historyFor(cfg), Remote: remoteFor(cfg, host), Medium: mediumFor(cfg, host),
	})
	return code, out.String() + diag.String()
}

// TestEveryCommandThatReadsTheRulebookLoadsItOnce: each command over a
// rulebook kept as tables loads the rulebook's files once, whatever steps of
// it read the rulebook, and the rows standing is read over at most once. Those
// cannot be in the rulebook's load: the proof grid's facts among them are read
// from the rulebook once it is loaded. A command that writes loads what it
// would write, and no more.
// Risk: a command loads the rulebook twice and takes twice the time.
func TestEveryCommandThatReadsTheRulebookLoadsItOnce(t *testing.T) {
	t.Parallel()
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := t.TempDir()
	must := func(args ...string) {
		t.Helper()
		if _, code, said := loadsOf(t, cfg, dir, args...); code != 0 {
			t.Fatalf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
	commit := func() {
		t.Helper()
		for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "state", "--allow-empty"}} {
			configtest.MustGit(t, dir, nil, args...)
		}
	}
	commit()
	must("init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply")
	must("rule", "new", "--concern", "base.general", "--statement", "Say why.", "--strength", "must", "--apply")
	commit()
	releases := t.TempDir()
	for _, args := range [][]string{
		{"validate"}, {"validate", "--json"}, {"coverage"}, {"tools"},
		{"explain", "base.general.1"}, {"preset"},
		{"rule", "new", "--concern", "base.general", "--statement", "Say how.", "--strength", "may"},
		{"rule", "edit", "base.general.1", "--statement", "Say why not."},
		{"rule", "retire", "base.general.1"},
		{"release", "--releases", releases},
	} {
		if n, _, said := loadsOf(t, cfg, dir, args...); n.rulebook != 1 || n.standing > 1 || n.other != 0 {
			t.Errorf("gragas %v loaded the rulebook %d times, the standing rows %d times and %d other things, want 1, at most 1 and 0\n%s", args, n.rulebook, n.standing, n.other, said)
		}
	}
}

// TestTheStoreMainWiresLoadsOnce: the Store of a run is the one that keeps the
// rulebook it loaded. Risk: the wrapper is dropped from main and the count
// above, which wraps its own, still passes.
func TestTheStoreMainWiresLoadsOnce(t *testing.T) {
	t.Parallel()
	got := world(term.New(term.Options{Out: io.Discard}), lockConfig(t)).Store
	if want := hoststore.Once(hoststore.New(nil, nil)); fmt.Sprintf("%T", got) != fmt.Sprintf("%T", want) {
		t.Errorf("the run's store is a %T, want %T", got, want)
	}
}

// storeFolders is every folder of a loaded rulebook under temp.
func storeFolders(temp string) []string {
	var found []string
	_ = filepath.WalkDir(temp, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && strings.HasPrefix(d.Name(), "store-") {
			found = append(found, p)
		}
		return nil
	})
	return found
}

// TestACommandLeavesNoLoadedRulebook: a command that ends well, one that ends
// refused and one that is interrupted each remove the folder of the rulebook
// it loaded. Risk: every run leaves a copy of the rulebook on disk.
func TestACommandLeavesNoLoadedRulebook(t *testing.T) {
	temp := t.TempDir()
	if err := os.Chmod(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	// The store's private folders are made under the temp folder these name.
	names := configtest.TempNames(t)
	t.Setenv(names[0], temp)
	for _, v := range names[1:] {
		t.Setenv(v, temp)
	}
	cfg := lockConfig(t)
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"commit", "-qm", "state", "--allow-empty"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	for _, args := range [][]string{
		{"init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"},
		{"rule", "new", "--concern", "base.general", "--statement", "Say why.", "--strength", "must", "--apply"},
	} {
		if _, code, said := loadsOf(t, cfg, dir, args...); code != 0 {
			t.Fatalf("gragas %v: exit %d\n%s", args, code, said)
		}
	}
	for _, c := range []struct {
		name        string
		interrupted bool
		well        bool
		args        []string
	}{
		{name: "ends well", well: true, args: []string{"validate"}},
		{name: "ends refused", args: []string{"explain", "base.general.9"}},
		{name: "interrupted", interrupted: true, args: []string{"validate"}},
	} {
		ctx, stop := context.WithCancel(t.Context())
		var seen []string
		watched := porttest.AfterLoad(hoststore.New(contract.TableFiles(), nil), func() {
			seen = append(seen, storeFolders(temp)...)
			if c.interrupted {
				stop()
			}
		})
		code, said := ranOver(ctx, t, cfg, dir, watched, c.args...)
		stop()
		if (code == 0) != c.well {
			t.Errorf("%s: exit %d\n%s", c.name, code, said)
		}
		if len(seen) == 0 {
			t.Errorf("%s: no rulebook's folder was there during the run, so this proves nothing\n%s", c.name, said)
		}
		if left := storeFolders(temp); len(left) != 0 {
			t.Errorf("%s: left %v", c.name, left)
		}
	}
}
