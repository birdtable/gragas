package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unreadCache is a medium whose releases cache holds the release and cannot be
// read at it.
type unreadCache struct{ port.Medium }

func (unreadCache) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, fmt.Errorf("%w at the tag v1.0.0: permission denied", port.ErrCacheUnread)
}

// TestACheckThatCannotReadTheCacheDoesNotEndDone: a check that failed to read
// the releases cache does not end done, with --ci or without, and says what
// failed, not that the release is not on this machine.
//
// Risk: a CI job is green with no rule checked.
func TestACheckThatCannotReadTheCacheDoesNotEndDone(t *testing.T) {
	t.Parallel()
	for name, ci := range map[string]bool{"plain": false, "--ci": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.ask.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			e.ask.NeedInstall = ci
			e.medium = func(m port.Medium) port.Medium { return unreadCache{m} }
			ran := e.run(t, "check")
			if !errors.Is(ran.err, port.ErrCacheUnread) || ran.check.NotInstalled != nil {
				t.Fatalf("got %+v, %v; want an error matching port.ErrCacheUnread", ran.check, ran.err)
			}
			if says := ran.err.Error(); !strings.Contains(says, "permission denied") || strings.Contains(says, "not on this machine") {
				t.Errorf("it says %q; want what failed, and not that the release is not here", says)
			}
		})
	}
}
