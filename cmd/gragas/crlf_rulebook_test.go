package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// rulebookRepo makes dir a repository that runs no auto gc or maintenance.
func rulebookRepo(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "gc.auto", "0"},
		{"config", "maintenance.auto", "false"},
		{"config", "user.name", "t"},
		{"config", "user.email", "t@example.invalid"},
	} {
		configtest.MustGit(t, dir, nil, args...)
	}
}

// TestARulebookMadeByInitIsReadInACloneThatWritesCRLF: init's attributes keep
// the tables as committed, and without them check says the lines end in CR LF.
func TestARulebookMadeByInitIsReadInACloneThatWritesCRLF(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{true, false} {
		cfg := lockConfig(t)
		// The state folder is trusted only where no other account may write.
		if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
			t.Fatal(err)
		}
		cfg.Settings.Programs.Git = configtest.Git(t)
		cfg.BaseRef = "HEAD"
		dir := testenv.TempDir(t)
		rulebookRepo(t, dir)
		if _, code, said := loadsOf(t, cfg, dir, "init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"); code != 0 {
			t.Fatalf("init: exit %d\n%s", code, said)
		}
		if !held {
			if err := os.Remove(filepath.Join(dir, ".gitattributes")); err != nil {
				t.Fatal(err)
			}
		}
		// check holds the history to HEAD, so there is a commit to answer on
		for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "--allow-empty", "-m", "rulebook"}} {
			configtest.MustGit(t, dir, nil, args...)
		}
		_, want, answered := loadsOf(t, cfg, dir, "check")
		crlfCheckout(t, dir)
		_, code, said := loadsOf(t, cfg, dir, "check")
		if held {
			if code != want {
				t.Errorf("check of the checkout: exit %d\n%s\nwhere the rulebook answers %d\n%s", code, said, want, answered)
			}
		} else if code == 0 || !strings.Contains(said, "ends its lines in CR LF") {
			t.Errorf("check of the checkout without the attributes: exit %d\n%s", code, said)
		}
	}
}

// TestAByteHeldFolderOfARulebookKeepsItsBytes: a module and a pair with CR LF
// ends are committed and checked out as they were written, under the attributes
// init makes, also where the owner's file called the module binary before.
// Risk: a rulebook committed with a broken module or a pair that lost what it
// shows.
func TestAByteHeldFolderOfARulebookKeepsItsBytes(t *testing.T) {
	t.Parallel()
	for name, owners := range map[string]string{"no line of the owner's": "", "the owner's own binary line": "*.wasm binary\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := lockConfig(t)
			// The state folder is trusted only where no other account may write.
			if err := os.Chmod(filepath.Dir(cfg.StateDir), 0o700); err != nil {
				t.Fatal(err)
			}
			cfg.Settings.Programs.Git = configtest.Git(t)
			dir := testenv.TempDir(t)
			rulebookRepo(t, dir)
			if owners != "" {
				writeIn(t, dir, ".gitattributes", owners)
			}
			if _, code, said := loadsOf(t, cfg, dir, "init", "--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"); code != 0 {
				t.Fatalf("init: exit %d\n%s", code, said)
			}
			files := map[string]string{
				"plugins/x/1.0.0/plugin.wasm": "\x00\r\n\xff",
				"pairs/go.a.1/bad.go":         "package a\r\n",
				"presets/go/config.yml":       "a: 1\r\n",
			}
			for at, data := range files {
				writeIn(t, filepath.Join(dir, filepath.Dir(at)), filepath.Base(at), data)
			}
			crlfCheckout(t, dir)
			for at, want := range files {
				got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(at)))
				if err != nil || string(got) != want {
					t.Errorf("%s checked out = %q, %v, want %q", at, got, err, want)
				}
			}
		})
	}
}
