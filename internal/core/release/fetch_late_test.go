package release_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// lateMedium is a medium whose source never sends a release in time.
type lateMedium struct{ port.Medium }

func (lateMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, fmt.Errorf("git fetch: %w", model.ErrFetchLate)
}

// TestAFetchNotInTimeNamesTheNextStep: a release the source's host had not
// sent by the deadline is answered with what to do next, over its own cause.
// Risk: a late host is a failed run with nothing to do about it.
func TestAFetchNotInTimeNamesTheNextStep(t *testing.T) {
	t.Parallel()
	p := world(t, releaseFiles()).Ports()
	want := release.Want{Source: source, Version: version, ContentHash: fingerprintOf(releaseFiles()), Field: field}
	_, err := release.Fetch(t.Context(), port.Readers{Medium: lateMedium{p.Medium}, Remote: p.Remote}, p.Tree, cache, want, nil)
	if !errors.Is(err, model.ErrFetchLate) || !strings.Contains(err.Error(), "run the same command again") {
		t.Errorf("%v; want model.ErrFetchLate with the next step", err)
	}
}
