package main

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/port"
)

// bundlesOf is the plugins of a folder: a rulebook's own, as host/fs reads them,
// and a pinned project's from the releases cache.
func bundlesOf(tree *hostfs.Tree, cfg config.Config, say wordSay) port.Bundles {
	return coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own:   hostfs.NewBundles(tree, hostfs.DefaultLimits()),
		Ports: port.Ports{Tree: tree, Owned: tree, FileNames: tree},
		Readers: func() (port.Readers, error) {
			g, err := gitFor(cfg, tree, say, "plugins")
			if errors.Is(err, root.ErrNoGit) {
				return port.Readers{
					Medium: root.NoMedium{SettingsFile: cfg.SettingsFile}, Remote: root.NoRemote{SettingsFile: cfg.SettingsFile},
				}, nil
			} else if err != nil {
				return port.Readers{}, fmt.Errorf("the git the settings name could not be made ready to read the releases cache: %w", err)
			}
			return port.Readers{Medium: g, Remote: g}, nil
		},
		Cache: config.ReleasesDir(cfg.CacheDir), NamesFile: cfg.NamesFile, Say: say,
		PinFile: config.PinFile, Lock: config.ProjectPath(config.ProjectLock, ""),
	})
}
