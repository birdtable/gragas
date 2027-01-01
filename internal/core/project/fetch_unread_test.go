package project_test

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unreadMedium is a medium whose cache cannot be read.
type unreadMedium struct{ port.Medium }

func (unreadMedium) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, port.ErrCacheUnread
}

// TestAProjectFetchOverAnUnreadCacheFetchesAgain: a project's fetch over a
// cache that cannot be read reads the source again, held to the lock or to the
// hash as any fetched copy is, and its dry run says the release is missing.
// Risk: the one command the refusal names stops on the cache it is to mend.
func TestAProjectFetchOverAnUnreadCacheFetchesAgain(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	p := fetchWorld(t).Ports()
	locked := holding(from(p, ""), lockedAt(sum))
	locked.Medium = unreadMedium{locked.Medium}
	dry, err := project.FetchPlan(t.Context(), p.Tree, p.FileNames, locked, repoDir, pinName)
	if err != nil || dry.State != model.FetchMissing {
		t.Errorf("FetchPlan = %+v, %v; want %q", dry, err, model.FetchMissing)
	}
	got, err := project.Fetch(t.Context(), p.Tree, p.FileNames, locked, repoDir, pinName)
	if err != nil || got.State != model.FetchPlaced || got.Sum != sum {
		t.Errorf("Fetch = %+v, %v; want %q with the sum %s", got, err, model.FetchPlaced, sum)
	}
	at := hashed(from(p, ""), sum)
	at.Medium = unreadMedium{at.Medium}
	got, err = project.FetchAt(t.Context(), p.Tree, p.FileNames, at, repoDir, pinName)
	if err != nil || got.State != model.FetchPlaced || got.Sum != sum {
		t.Errorf("FetchAt = %+v, %v; want %q with the sum %s", got, err, model.FetchPlaced, sum)
	}
}
