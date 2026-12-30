package root

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/port"
)

// releases is how a run reads the parent and the imports its rulebook pins
// (coreapi.Releases): the releases folder of the cache, the contract's
// schemas, fetched only when fetch says so, and again the line that reads
// them again.
func (s *session) releases(fetch bool, again string) coreapi.Releases {
	return coreapi.Releases{Cache: config.ReleasesDir(s.p.Config.CacheDir), Contracts: s.p.Contract, Fetch: fetch, Again: again,
		Say: coreapi.SayBeforeCut(s.p.World.Owned, s.p.Config.NamesFile)}
}

// withRemote is the world w with the Remote port of the run made from the git
// the settings name, which fetches a pinned release and reads the releases
// cache. With no git named, or in a build with none, the Remote is NoRemote,
// and a pinned release is not ready.
func (s *session) withRemote(w port.Ports, run string) (port.Ports, error) {
	r, err := s.p.Remote(run)
	if errors.Is(err, ErrNoGit) {
		w.Remote = NoRemote{SettingsFile: s.p.Config.SettingsFile}
		w.Medium = NoMedium{SettingsFile: s.p.Config.SettingsFile}
		return w, nil
	} else if err != nil {
		return w, fmt.Errorf("the git the settings name could not be made ready to read the releases cache: %w", err)
	}
	w.Remote = r
	m, err := s.p.Medium(run)
	if errors.Is(err, ErrNoGit) {
		w.Medium = NoMedium{SettingsFile: s.p.Config.SettingsFile}
		return w, nil
	} else if err != nil {
		return w, fmt.Errorf("the git the settings name could not be made ready to read the releases cache: %w", err)
	}
	w.Medium = m
	return w, nil
}
