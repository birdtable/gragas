package main

import (
	"errors"
	testenv "github.com/birdtable/go-testkit"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/scaletest"
)

// TestOnlyAReadCommandLoadsTheSpeedCopy: validate, explain, coverage,
// tools and query load by the store that keeps a copy, and every other command,
// the gates among them, by the plain one. In CI every command loads the plain
// one. Risk: a gate judges a copy that was changed with its digest.
func TestOnlyAReadCommandLoadsTheSpeedCopy(t *testing.T) {
	t.Parallel()
	cfg := lockConfig(t)
	// The state folder is trusted only where no other account may write.
	if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.Settings.Programs.Git = configtest.Git(t)
	dir := testenv.TempDir(t)
	// loaded answers how often one command loaded by each store.
	loaded := func(cfg config.Config, args ...string) (int, int, int, string) {
		t.Helper()
		plain, plainLoads := porttest.CountLoads(hoststore.New(storeFiles(), nil, coreapi.StoreFill()...))
		copied, copiedLoads := porttest.CountLoads(hoststore.New(storeFiles(), nil, coreapi.StoreFill()...))
		read := hoststore.Once(copied)
		defer func() {
			if err := read.Close(); err != nil {
				t.Error(err)
			}
		}()
		code, said := ranReading(t.Context(), t, cfg, dir, runStores{plain: plain, read: read}, args...)
		return plainLoads(), copiedLoads(), code, said
	}
	must := func(args ...string) {
		t.Helper()
		if _, _, code, said := loaded(cfg, args...); code != 0 {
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

	for _, args := range [][]string{{"validate"}, {"coverage"}, {"tools"}, {"explain", "base.general.1"}} {
		if plain, copied, _, said := loaded(cfg, args...); plain != 0 || copied != 1 {
			t.Errorf("gragas %v loaded %d times by the plain store and %d by the copy's, want 0 and 1\n%s", args, plain, copied, said)
		}
		ci := cfg
		ci.CI = true
		if plain, copied, _, said := loaded(ci, args...); plain != 1 || copied != 0 {
			t.Errorf("gragas %v in CI loaded %d times by the plain store and %d by the copy's, want 1 and 0\n%s", args, plain, copied, said)
		}
	}
	// A query loads more than once: the rules, and the tables they stand on.
	ask := []string{"query", "SELECT rule_id FROM rules"}
	if plain, copied, code, said := loaded(cfg, ask...); plain != 0 || copied == 0 || code != 0 {
		t.Errorf("gragas %v: exit %d, loaded %d times by the plain store and %d by the copy's, want none by the plain one\n%s", ask, code, plain, copied, said)
	}
	ci := cfg
	ci.CI = true
	if plain, copied, code, said := loaded(ci, ask...); plain == 0 || copied != 0 || code != 0 {
		t.Errorf("gragas %v in CI: exit %d, loaded %d times by the plain store and %d by the copy's, want none by the copy's\n%s", ask, code, plain, copied, said)
	}
	releases := testenv.TempDir(t)
	for _, args := range [][]string{
		{"check"}, {"fetch"}, {"release", "--releases", releases}, {"prove"},
		{"rule", "new", "--concern", "base.general", "--statement", "Say how.", "--strength", "may"},
	} {
		plain, copied, _, said := loaded(cfg, args...)
		if copied != 0 {
			t.Errorf("gragas %v loaded %d times by the copy's store, want none\n%s", args, copied, said)
		}
		if args[0] == "fetch" && plain != 1 {
			t.Errorf("gragas %v loaded %d times by the plain store, want once\n%s", args, plain, said)
		}
		// A release that loaded nothing would prove nothing here.
		if args[0] == "release" && plain != 1 {
			t.Errorf("gragas %v loaded %d times by the plain store, want once\n%s", args, plain, said)
		}
	}
}

// TestTheReadStoreMainWiresKeepsACopy: the store main gives the read commands
// keeps a copy of a large rulebook in a folder of the cache that is this
// account's alone, and a folder another account reads is passed over and
// said. Risk: every command loads the files and nobody is told, or the
// rulebook is copied where others read it.
func TestTheReadStoreMainWiresKeepsACopy(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Rules(45)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		wider bool
	}{{name: "made private"}, {name: "read by others", wider: true}} {
		// with no mode kept, a chmod widens no folder for another account
		if c.wider && !testenv.KeepsModes(t) {
			continue
		}
		cfg := lockConfig(t)
		if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
			t.Fatal(err)
		}
		folder := filepath.Join(cfg.CacheDir, config.CopyFolder)
		if c.wider {
			if err := os.MkdirAll(folder, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(folder, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		var said []string
		tree := newTree(t)
		lock := &hostfs.Lock{Dir: cfg.StateDir, Clock: clock.Clock{}}
		s := hoststore.Once(copiedStore(tree, cfg, lock, func(msg string) { said = append(said, msg) }))
		rb, err := b.Load(t.Context(), s)
		if err != nil {
			t.Fatal(err)
		}
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
		found, err := filepath.Glob(filepath.Join(folder, "*", "*.duckdb"))
		if err != nil {
			t.Fatal(err)
		}
		if c.wider {
			if len(found) != 0 || !strings.Contains(strings.Join(said, "\n"), "no speed copy is kept") {
				t.Errorf("%s: copies %v, said %q; want none and said", c.name, found, said)
			}
			continue
		}
		if len(found) != 1 || len(said) != 0 {
			t.Errorf("%s: copies %v, said %q; want one and nothing", c.name, found, said)
		}
	}
}

// TestACacheMovedIntoWhatACloneCarriesKeepsNoCopy: a cache folder a variable
// moved into the working folder, or into the repository around it, is made
// nowhere and keeps no copy, which is said, and the load answers from the
// files. The control row moves it outside both, where the copy is made. Not
// parallel: it changes the working folder. Risk: a rulebook read from a copy
// that came with a clone. Planted: copyFolder judging the folder
// against no root (both red), or against the working folder alone (the second
// red).
func TestACacheMovedIntoWhatACloneCarriesKeepsNoCopy(t *testing.T) {
	b, err := scaletest.Rules(45)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		// made is the folders made in an empty one; work and cache are the
		// working folder and the cache folder in it.
		made, work, cache string
		kept              bool
	}{
		{"in the working folder", "work", "work", "work/cache", false},
		{"in the repository around the working folder", "clone/.git", "clone/sub", "clone/cache", false},
		{"outside both", "clone/.git", "clone/sub", "moved", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := lockConfig(t)
			base := filepath.Dir(cfg.StateDir)
			if err := os.Chmod(base, 0o700); err != nil {
				t.Fatal(err)
			}
			work := filepath.Join(base, filepath.FromSlash(c.work))
			for _, dir := range []string{filepath.Join(base, filepath.FromSlash(c.made)), work} {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(work)
			cfg.CacheDir = filepath.Join(base, filepath.FromSlash(c.cache))
			var said []string
			s := hoststore.Once(copiedStore(newTree(t), cfg, &hostfs.Lock{Dir: cfg.StateDir, Clock: clock.Clock{}}, func(msg string) { said = append(said, msg) }))
			rb, err := b.Load(t.Context(), s)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := scaletest.FileRules(t.Context(), rb, b.Written())
			if err != nil || len(rows.Rows) != b.Applying() {
				t.Errorf("%d rules apply, %v; want %d", len(rows.Rows), err, b.Applying())
			}
			if err := rb.Close(); err != nil {
				t.Error(err)
			}
			if err := s.Close(); err != nil {
				t.Error(err)
			}
			if c.kept {
				found, err := filepath.Glob(filepath.Join(cfg.CacheDir, config.CopyFolder, "*", "*.duckdb"))
				if err != nil || len(found) != 1 || len(said) != 0 {
					t.Errorf("copies %v, %v, said %q; want one and nothing", found, err, said)
				}
				return
			}
			if _, err := os.Lstat(cfg.CacheDir); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the cache folder is there: %v", err)
			}
			if !strings.Contains(strings.Join(said, "\n"), "no speed copy is kept") {
				t.Errorf("said %q; want that no speed copy is kept", said)
			}
		})
	}
}
