package release_test

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

type unreadCache struct{ port.Medium }

func (unreadCache) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, port.ErrCacheUnread
}

// TestAFetchOverAnUnreadCacheFetchesAgain: a release the cache holds and cannot
// be read at is fetched from the source again. Planted failure: Fetch ending at
// the failed read, which leaves a damaged cache for a person to remove.
func TestAFetchOverAnUnreadCacheFetchesAgain(t *testing.T) {
	t.Parallel()
	p := world(t, releaseFiles()).Ports()
	want := release.Want{Source: source, Version: version, ContentHash: fingerprintOf(releaseFiles()), Field: field}
	got, err := release.Fetch(t.Context(), port.Readers{Medium: unreadCache{p.Medium}, Remote: p.Remote}, p.Tree, cache, want, nil)
	if err != nil || !got.Fresh {
		t.Fatalf("Fetch over an unread cache = %+v, %v; want the release fetched fresh", got, err)
	}
}
