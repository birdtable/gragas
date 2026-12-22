package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// loadsOf runs one command in dir over the adapters main wires and answers how
// often it loaded a rulebook, with what it said.
func loadsOf(t *testing.T, cfg config.Config, dir string, args ...string) (int, int, string) {
	t.Helper()
	var out, diag bytes.Buffer
	o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
	w := world(o, cfg)
	w.Steps = tools(cfg, 0)
	host := w.Tree.(*hostfs.Tree)
	t.Cleanup(func() { _ = host.Close() })
	w.Tree = inFolder{Tree: w.Tree, dir: dir}
	counted, loads := porttest.CountLoads(hoststore.New(contract.TableFiles()))
	w.Store = hoststore.Once(counted)
	code := root.Execute(t.Context(), root.Process{
		Args: args, Stdout: &out, Config: cfg, Runs: hostfs.Runs{}, TOML: toml.Reader{}, World: w,
		Contract: jsonschema.Embedded(w.Assets, contractSchemas),
		Readers:  coreapi.LoadReaders(w.Assets), Tiers: coreapi.LoadTiers(w.Assets),
		Diagnostics: d, History: historyFor(cfg), Remote: remoteFor(cfg), Medium: mediumFor(cfg),
	})
	return loads(), code, out.String() + diag.String()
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
			c := exec.CommandContext(t.Context(), cfg.Settings.Programs.Git, args...) //nolint:gosec // the git of the test's host, with arguments written here
			c.Dir = dir
			if said, err := c.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, said)
			}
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
	got := world(term.New(term.Options{Out: io.Discard}), lockConfig(t)).Store
	if want := hoststore.Once(hoststore.New(nil)); fmt.Sprintf("%T", got) != fmt.Sprintf("%T", want) {
		t.Errorf("the run's store is a %T, want %T", got, want)
	}
}
