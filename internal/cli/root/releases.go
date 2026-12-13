package root

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releases is how a run reads the parent and the imports its rulebook pins
// (coreapi.Releases): the releases folder of the cache, the contract's
// schemas, fetched only when fetch says so, and again the line that reads
// them again.
func (s *session) releases(fetch bool, again string) coreapi.Releases {
	return coreapi.Releases{Cache: config.ReleasesDir(s.p.Config.CacheDir), Contracts: s.p.Contract, Fetch: fetch, Again: again}
}

// overlayAsk is the change ask of an overlay, whose parent is read from the
// releases cache, and fetched into it only by a run with --apply; and the
// world w with the run's Remote, which reads and fetches it.
func (s *session) overlayAsk(w port.Ports, ask model.ChangeAsk) (port.Ports, coreapi.OverlayAsk, error) {
	rs := s.releases(s.applied, ask.Applies)
	ask.Cache = rs.Cache
	w, err := s.withRemote(w, ask.Run)
	return w, coreapi.OverlayAsk{ChangeAsk: ask, Contracts: rs.Contracts, Fetch: rs.Fetch}, err
}

// withRemote is the world w with the Remote port of the run made from the git
// the settings name, which fetches a pinned release and reads the releases
// cache. With no git named, or in a build with none, the Remote is NoRemote,
// and a pinned release is not ready.
func (s *session) withRemote(w port.Ports, run string) (port.Ports, error) {
	r, err := s.p.Remote(run)
	if errors.Is(err, ErrNoGit) {
		w.Remote = NoRemote{}
		w.Medium = NoMedium{}
		return w, nil
	} else if err != nil {
		return w, fmt.Errorf("the git the settings name could not be made ready to read the releases cache: %w", err)
	}
	w.Remote = r
	if s.p.Medium == nil {
		return w, nil // a test platform that names no Medium keeps the world's
	}
	m, err := s.p.Medium(run)
	if errors.Is(err, ErrNoGit) {
		w.Medium = NoMedium{}
		return w, nil
	} else if err != nil {
		return w, fmt.Errorf("the git the settings name could not be made ready to read the releases cache: %w", err)
	}
	w.Medium = m
	return w, nil
}
