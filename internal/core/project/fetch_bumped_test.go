package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// stating is what Fetch brings a release with over p, the tag of each version
// stating what stated holds for it.
func stating(p port.Ports, stated map[string]string) project.FetchFrom {
	out := from(p, "")
	out.Stated = func(_ model.TagInfo, _, version string) (string, error) { return stated[version], nil }
	return out
}

// TestFetchBringsTheLocksAndThePinsRelease: with the pin a version past the
// lock, one fetch keeps both releases, the lock's held to the lock and the
// pin's to its tag; a pin's release whose tag states no fingerprint is not
// kept.
//
// Risk: a check in CI never has the release a bot's commit names.
func TestFetchBringsTheLocksAndThePinsRelease(t *testing.T) {
	t.Parallel()
	locked := releaseSum(t)
	next := map[string]string{"parts.yaml": "layers: [] # next\n"}
	bumped := strings.Replace(lockedPin, `"version":"1.0.0"`, `"version":"1.1.0"`, 1)
	fresh := fetchWorld(t)
	fresh.SeedRelease(releaseFrom, "v1.1.0", next)
	fresh.Seed(repoDir, git(map[string]string{pinName: bumped}))
	first, err := project.FetchAt(t.Context(), fresh.Ports().Tree, fresh.Ports().FileNames, from(fresh.Ports(), ""), repoDir, pinName)
	if err != nil || first.Sum == "" || first.Sum == locked {
		t.Fatalf("the sum of 1.1.0 = %+v, %v", first, err)
	}
	for name, c := range map[string]struct {
		states string
		state  model.FetchState
		kept   bool
	}{
		"its tag states its fingerprint": {states: first.Sum, state: model.FetchPlaced, kept: true},
		"its tag states none":            {state: model.FetchFirst},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := fetchWorld(t)
			w.SeedRelease(releaseFrom, "v1.1.0", next)
			w.Seed(repoDir, git(map[string]string{pinName: bumped}))
			got, err := project.Fetch(t.Context(), w.Ports().Tree, w.Ports().FileNames, holding(stating(w.Ports(), map[string]string{"1.1.0": c.states}), lockedAt(locked)), repoDir, pinName)
			if err != nil || got.State != model.FetchPlaced || got.Sum != locked || got.Pinned == nil ||
				got.Pinned.Version != "1.1.0" || got.Pinned.Sum != first.Sum || got.Pinned.State != c.state {
				t.Fatalf("Fetch = %+v (pinned %+v), %v", got, got.Pinned, err)
			}
			for tag, want := range map[string]bool{"v1.0.0": true, "v1.1.0": c.kept} {
				_, err := cachedRoot(t.Context(), w.Ports().Medium, releaseFrom, tag)
				if (err == nil) != want || (err != nil && !errors.Is(err, port.ErrNotFetched)) {
					t.Errorf("the cache's copy of %s: %v, want it kept: %v", tag, err, want)
				}
			}
		})
	}
}

// TestFetchHoldsTheTreeToTheLockAndItsTag: the lock's release is kept only
// where its tree is what the lock holds and what its tag states, where the tag
// states one.
//
// Risk: an edited lock, or a moved tag, puts another tree in the cache.
func TestFetchHoldsTheTreeToTheLockAndItsTag(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	other := "t2:" + strings.Repeat("a", 64)
	for name, c := range map[string]struct {
		lock, states string
		refused      bool
	}{
		"both say the tree":       {lock: sum, states: sum},
		"the tag states none":     {lock: sum},
		"the tag says another":    {lock: sum, states: other, refused: true},
		"the lock says another":   {lock: other, states: sum, refused: true},
		"both say another, alike": {lock: other, states: other, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := fetchWorld(t)
			_, err := project.Fetch(t.Context(), w.Ports().Tree, w.Ports().FileNames, holding(stating(w.Ports(), map[string]string{"1.0.0": c.states}), lockedAt(c.lock)), repoDir, pinName)
			_, tagged := errors.AsType[*project.TagRefused](err)
			_, hashed := errors.AsType[*project.HashRefused](err)
			if (tagged || hashed) != c.refused || (!c.refused && err != nil) {
				t.Fatalf("Fetch = %v, want refused: %v", err, c.refused)
			}
			if kept := cachedCopy(t, w) != ""; kept == c.refused {
				t.Errorf("the copy was kept: %v", kept)
			}
		})
	}
}
