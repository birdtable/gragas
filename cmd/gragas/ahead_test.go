package main

import (
	"bytes"
	"testing"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/port"
)

// aheadPlugins is Plugins that counts the ends of what compiles ahead.
type aheadPlugins struct {
	port.Plugins
	ended int
}

func (a *aheadPlugins) StopAhead() { a.ended++ }

// TestTheEndOfARunStopsWhatCompilesAhead: a run ends what its plugin host
// compiles ahead, through the world's own wrapper, and the world's host is one
// that has such an end.
// Planted failure: runTree without the call.
func TestTheEndOfARunStopsWhatCompilesAhead(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	o := term.New(term.Options{Out: &out})
	w := testWorld(t, o, config.Config{})
	locked, ok := w.Plugins.(coreapi.LockedPlugins)
	if !ok {
		t.Fatalf("the world's plugins are %T", w.Plugins)
	}
	if _, ok := locked.Plugins.(interface{ StopAhead() }); !ok {
		t.Errorf("the world's plugin host, %T, has no StopAhead", locked.Plugins)
	}
	host := &aheadPlugins{Plugins: locked.Plugins}
	locked.Plugins = host
	w.Plugins = locked
	code := runTree(t.Context(), root.Process{Args: []string{"version"}, Stdout: &out, Runs: hostfs.Runs{}, World: w, Flags: o.AddFlags, Diagnostics: o})
	if code != 0 || host.ended != 1 {
		t.Errorf("gragas version ended %d and stopped what compiles ahead %d times; want 0 and once\n%s", code, host.ended, out.String())
	}
	aheadOf(nil)()
}
