package root

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// TestNoRemoteReadsNoTip: the Remote of a run with no git answers a tip
// read port.ErrUnavailable and ErrNoGit, with nothing read. Planted
// failure: a TipFile that answers an empty file at no commit, as though
// the source's list withdrew nothing.
func TestNoRemoteReadsNoTip(t *testing.T) {
	t.Parallel()
	got, err := NoRemote{}.TipFile(t.Context(), "/src/book", "withdrawn.yaml")
	if !errors.Is(err, port.ErrUnavailable) || !errors.Is(err, ErrNoGit) || got.Bytes != nil || got.Commit != "" || got.Cached {
		t.Errorf("NoRemote.TipFile = %+v, %v; want port.ErrUnavailable and nothing", got, err)
	}
}
