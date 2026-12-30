// Command gragas-subset is the subset build of gragas: the same command tree
// with the Assets port filled by an adapter that answers port.ErrUnavailable,
// so it links no embedded file (arch.layers.13). The gate builds it in
// every run and checks its package list; nothing ships it.
package main

import (
	"context"
	"os"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/toml"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/port"
)

// world is the ports as far as they are built, as cmd/gragas fills
// them, with Assets answering ErrUnavailable.
func world(out port.Terminal) port.Ports {
	tree := &hostfs.Tree{}
	return port.Ports{
		Tree:     tree,
		Owned:    tree,
		Clock:    clock.Clock{},
		Assets:   unavailable{},
		Remote:   root.NoRemote{},
		Medium:   root.NoMedium{},
		History:  root.NoHistory{},
		Terminal: out,
	}
}

func main() {
	// No signal is handled here: this build links no host/term, whose palette is
	// an embedded file, so no kit stands in front of the tree and Ctrl+C
	// takes Go's default. It is built to be checked and never run or shipped
	// (cmd/gragas leaves its signals to the kit). For the same reason the tree
	// has no output flags here: they are the terminal's.
	ctx := context.Background()
	cfg, problem := config.Load(os.Getenv, root.ConfigFile(ctx, os.Args[1:], nil), hosttrust.ReadOwned)
	os.Exit(root.Execute(ctx, root.Process{
		Args:        os.Args[1:],
		Stdout:      os.Stdout,
		Config:      cfg,
		Problem:     problem,
		Runs:        hostfs.Runs{},
		TOML:        toml.Reader{},
		World:       world(noTerminal{}),
		Diagnostics: noTerminal{},
		Remote:      root.NoGitRemote,
		Medium:      root.NoGitMedium,
	}))
}
