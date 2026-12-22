package tool_test

import (
	"path/filepath"
	"testing"

	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// openSSLConf is the variable that names OpenSSL's config file.
const openSSLConf = "OPENSSL_CONF"

// TestAHeldRunLooksForOpenSSLsConfigInItsHomeAlone: behind the block a tool is
// told that OpenSSL's config file is one below the run's Home, where none is,
// whether the Home is the run's own or the settings', and whatever a grant's
// cache variable of the same name says; no folder is granted for it. A run
// with no block is told nothing. Node ends with 13 before it reads its script
// when the machine's config file is there and may not be read, as it is behind
// the block, and goes on when there is none. This test starts no node: it
// holds what a run is told.
// Risk: no node tool runs behind the block, or the machine's folder of keys is
// granted so that one does.
// Planted: the variable left out (each held row red); a path outside the Home
// (each held row red); it given before the cache variables (the cache row red);
// it given to every run (the last row red).
func TestAHeldRunLooksForOpenSSLsConfigInItsHomeAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		ownHome, cached, open bool
	}{
		"a home of the run's own":        {ownHome: true},
		"the settings' home":             {},
		"a grant's cache variable names": {ownHome: true, cached: true},
		"a run with no block":            {ownHome: true, open: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := private(t)
			prog := program(t, private(t)+"/lint-a", answering(fake.PrintEnv(openSSLConf)))
			cfg := tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C",
				VersionWait: versionWait, Self: self(t)}
			if !c.ownHome {
				cfg.Home = private(t)
			}
			s := stepScope(t, root, false)
			if c.cached {
				s = cached(t, root, "1.0.0")
				s.Manifest.Programs[0].Found.CacheVars = []string{openSSLConf}
				cfg.Cache = private(t) + "/tools"
			}
			if !c.open {
				s.Floor, s.Scratch.Level = plugin.LevelSandboxed, model.Sandboxed
			}
			res, err := stepRunOf(t, bind(t, tool.New(cfg), s))
			if err != nil {
				t.Fatalf("the step: %v", err)
			}
			got := text(t, res.Stdout)
			if c.open {
				if got != "unset" {
					t.Errorf("a run with no block is given %s = %q; want none", openSSLConf, got)
				}
				return
			}
			h := heldTo(t, s.Scratch.Dir)
			if len(h.ReadWrite) < 2 {
				t.Fatalf("read-write = %q; want the scratch folder, then the Home", h.ReadWrite)
			}
			home := h.ReadWrite[1]
			if !filepath.IsAbs(got) || got == home || !beneath(home, got) {
				t.Errorf("%s = %q; want a file below the Home %s", openSSLConf, got, home)
			}
			if fileThere(got) {
				t.Errorf("%s names %s, which is there; want a file that is not", openSSLConf, got)
			}
			if want := []string{realDir(t, filepath.Dir(prog))}; len(h.ReadOnly) != 1 || h.ReadOnly[0] != want[0] {
				t.Errorf("read-only = %q; want the program's folder alone, %q", h.ReadOnly, want)
			}
		})
	}
}
