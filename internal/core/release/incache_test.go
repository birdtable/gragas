package release_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/port"
)

// TestInCacheMarksOnlyWhatTheCacheIsAtFaultFor: a failure to read the cache's
// copy is marked, saying its cause's words and matching it, so what a command
// prints of it does not change. A release refused, one this run cannot read, a
// source in no form and a source not looked at stay as they are. Planted
// failure: every error marked.
func TestInCacheMarksOnlyWhatTheCacheIsAtFaultFor(t *testing.T) {
	t.Parallel()
	cause := errors.New("no leave to read")
	got := release.InCache(cause)
	if _, marked := errors.AsType[*release.CacheError](got); !marked || !errors.Is(got, cause) || got.Error() != cause.Error() {
		t.Errorf("InCache(%v) = %#v", cause, got)
	}
	for name, err := range map[string]error{
		"refused":             &release.Refused{},
		"not ready":           &release.NotReady{},
		"a source in no form": fmt.Errorf("%w: none", port.ErrSourceForm),
		"a source not read":   fmt.Errorf("%w: none", port.ErrSourceUnread),
	} {
		got := release.InCache(err)
		if _, marked := errors.AsType[*release.CacheError](got); marked || !errors.Is(got, err) {
			t.Errorf("%s: InCache marked it: %#v", name, got)
		}
	}
}
