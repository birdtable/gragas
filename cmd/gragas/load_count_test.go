package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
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
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// loadsOf runs one command in dir over the adapters main wires and answers how
// often it loaded a rulebook, with what it said.
func loadsOf(t *testing.T, cfg config.Config, dir string, args ...string) (int, int, string) {
	t.Helper()
	counted, loads := porttest.CountLoads(hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...))
	code, said := ranOver(t.Context(), t, cfg, dir, counted, args...)
	return loads(), code, said
}

// ranOver runs one command in dir as main does, over its adapters, with the
// store beneath as the one that loads.
func ranOver(ctx context.Context, t *testing.T, cfg config.Config, dir string, beneath port.Store, args ...string) (int, string) {
	t.Helper()
	return ranReading(ctx, t, cfg, dir, runStores{plain: beneath}, args...)
}

// runStores is the store that loads for a run, and the read commands' one.
type runStores struct {
	plain, read port.Store
	// in is the run's standard input, nil for none.
	in io.Reader
}

// ranReading is ranOver over both stores of a run.
func ranReading(ctx context.Context, t *testing.T, cfg config.Config, dir string, stores runStores, args ...string) (int, string) {
	t.Helper()
	code, out, diag := ranApart(ctx, t, cfg, dir, stores, args...)
	return code, out + diag
}

// ranApart is ranReading with standard output and standard error apart.
func ranApart(ctx context.Context, t *testing.T, cfg config.Config, dir string, stores runStores, args ...string) (int, string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	o, d := term.New(term.Options{Out: &out, In: stores.in}), term.New(term.Options{Out: &diag})
	w := testWorld(t, o, cfg)
	w.Steps = tools(cfg, 0, nil, w.Sandbox, nil)
	host := w.Tree.(*hostfs.Tree)
	say := coreapi.SayBeforeCut(host, cfg.NamesFile)
	// A run holds its folders until it ends, as the program does until it
	// exits: Windows refuses to remove one held open, and a test removes some
	// between runs.
	defer func() {
		if err := host.Close(); err != nil {
			t.Errorf("close the tree: %v", err)
		}
	}()
	w.Tree = inFolder{Tree: w.Tree, dir: dir}
	w.Store = hoststore.Once(stores.plain)
	code := runTree(ctx, root.Process{
		Args: args, Stdout: &out, Config: cfg, Runs: hostfs.Runs{}, TOML: toml.Reader{}, World: w, ReadStore: stores.read,
		Contract: jsonschema.Embedded(w.Assets, contractSchemas),
		Readers:  coreapi.LoadReaders(w.Assets), Tiers: coreapi.LoadTiers(w.Assets),
		Flags:       o.AddFlags,
		Diagnostics: d, History: historyFor(cfg, say), Remote: remoteFor(cfg, host, say), Medium: mediumFor(cfg, host, say),
	})
	return code, out.String(), diag.String()
}

// TestEveryCommandThatReadsTheRulebookLoadsItOnce: each command over a
// rulebook kept as tables reaches the store once, whatever steps of it read
// the rulebook. A command that writes loads what it would write, and no more.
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
		if loads, _, said := loadsOf(t, cfg, dir, args...); loads != 1 {
			t.Errorf("gragas %v loaded the rulebook %d times, want once\n%s", args, loads, said)
		}
	}
}

// TestTheStoreMainWiresLoadsOnce: the Store of a run is the one that keeps the
// rulebook it loaded. Risk: the wrapper is dropped from main and the count
// above, which wraps its own, still passes.
func TestTheStoreMainWiresLoadsOnce(t *testing.T) {
	t.Parallel()
	got := testWorld(t, term.New(term.Options{Out: io.Discard}), lockConfig(t)).Store
	if want := hoststore.Once(hoststore.New(nil, nil)); fmt.Sprintf("%T", got) != fmt.Sprintf("%T", want) {
		t.Errorf("the run's store is a %T, want %T", got, want)
	}
}

// storeFolders is every folder of a loaded rulebook under temp.
func storeFolders(t *testing.T, temp string) []string {
	t.Helper()
	var found []string
	for _, e := range repotest.ListOrNone(t, temp, "") {
		if e.Dir && strings.HasPrefix(path.Base(e.Path), "store-") {
			found = append(found, filepath.Join(temp, filepath.FromSlash(e.Path)))
		}
	}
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
		watched := porttest.AfterLoad(hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...), func() {
			seen = append(seen, storeFolders(t, temp)...)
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
		if left := storeFolders(t, temp); len(left) != 0 {
			t.Errorf("%s: left %v", c.name, left)
		}
	}
}
