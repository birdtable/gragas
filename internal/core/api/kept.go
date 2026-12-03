package coreapi

// The explain index and the config cache as cache clear reaches them: the
// files past the keep age, counted and removed. The store itself is
// project.Cache's.

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// Kept is where this machine keeps the explain index and the config cache,
// as the settings place them.
type Kept struct {
	// Dir is the cache folder, "" when the machine has none.
	Dir string
	// Version is the gragas version that reads and writes the files.
	Version string
	// Rel is a kind's file for a root digest, relative to Dir:
	// config.CachePath.
	Rel func(kind, rootDigest string) string
	// Abs is where a Rel path is on the machine: config.Config.CacheFile.
	Abs func(rel string) string
}

// cache is the store of k over ports, and false when the machine has no cache
// folder or nothing was ever kept in it.
func (k Kept) cache(ports port.Ports) (project.Cache, bool, error) {
	if k.Dir == "" {
		return project.Cache{}, false, nil
	}
	root, err := ports.Tree.Open(k.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return project.Cache{}, false, nil
	}
	if err != nil {
		return project.Cache{}, false, fmt.Errorf("the cache folder could not be opened: %w", err)
	}
	return project.Cache{Tree: ports.Tree, Owned: ports.Owned, Writer: ports.Writer, Folder: root,
		Rel: k.Rel, Abs: k.Abs, Version: k.Version, Clock: ports.Clock}, true, nil
}

// KeptStale counts the files of the explain index and the config cache a clear
// at keepSeconds would remove. It writes nothing.
func KeptStale(ports port.Ports, k Kept, keepSeconds int64) (int, error) {
	c, ok, err := k.cache(ports)
	if !ok || err != nil {
		return 0, err
	}
	stale, err := c.Stale(keepSeconds)
	return len(stale), err
}

// KeptSweep removes the files of the explain index and the config cache past
// keepSeconds, and those that cannot be read whole, and answers how many.
func KeptSweep(ports port.Ports, k Kept, keepSeconds int64) (int, error) {
	c, ok, err := k.cache(ports)
	if !ok || err != nil {
		return 0, err
	}
	return c.Sweep(keepSeconds)
}
