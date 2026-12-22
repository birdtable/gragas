package main

import (
	"fmt"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port"
)

// cachedSources is the makers of a Remote and a Medium that read the releases
// cache through the git the settings name, as cmd/gragas reads a pinned
// release. -cached asks for them: a journey of a pinned project needs the
// release that init fetched.
func cachedSources(cfg config.Config, home string) (func(string) (port.Remote, error), func(string) (port.Medium, error)) {
	made := func(run string) (*git.Git, error) {
		g, err := git.New(git.Config{Git: cfg.Settings.Programs.Git, Releases: config.ReleasesDir(cfg.CacheDir), Home: home, Run: run, Mounts: cfg.Mounts})
		if err != nil {
			return nil, fmt.Errorf("-cached: %w", err)
		}
		return g, nil
	}
	return func(run string) (port.Remote, error) { return made(run) }, func(run string) (port.Medium, error) { return made(run) }
}
