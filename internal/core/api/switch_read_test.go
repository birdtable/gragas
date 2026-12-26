package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	switchRepo   = "/w/switching"
	switchFrom   = "https://example.com/from.git"
	switchTarget = "https://example.com/target.git"
)

// fetchCount is a medium that counts the releases asked of it and passes
// every call on.
type fetchCount struct {
	port.Medium
	n *int
}

func (r fetchCount) Release(ctx context.Context, from, version string) (model.Placed, error) {
	*r.n++
	return r.Medium.Release(ctx, from, version)
}

// switchWorld is a project pinned to pinned 0.9.0 of switchFrom, both that
// source and switchTarget holding the stand-in release (its bundle names
// fixture-parent) with renamed as that bundle's identity in the target's
// copy ("" keeps it). The releases cache holds the pinned release, as a
// project's load requires, and the target only when target is true. It answers the world and the content hash of each
// source's copy.
func switchWorld(t *testing.T, pinned, renamed string, target bool) (w *porttest.World, fromHash, toHash string) {
	t.Helper()
	w = porttest.NewWorld(t)
	readStandIns(w)
	w.SeedAssets(realContractSchemas(t))
	bundle := standIn(t)
	fromTag, _ := parentRelease(bundle)
	if renamed != "" {
		bundle = strings.Replace(bundle, `"name": "fixture-parent"`, `"name": "`+renamed+`"`, 1)
	}
	toTag, _ := parentRelease(bundle)
	fromHash, toHash = sumOf(t, switchFrom, fromTag), sumOf(t, switchTarget, toTag)
	w.SeedRelease(switchFrom, "v0.9.0", fromTag)
	w.SeedRelease(switchTarget, "v0.9.0", toTag)
	w.Seed(releasesCache, nil)
	held := map[string]string{switchFrom: fromHash}
	if target {
		held[switchTarget] = toHash
	}
	for src, hash := range held {
		want := release.Want{Source: src, Version: "0.9.0", ContentHash: hash}
		if _, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, want, nil); err != nil {
			t.Fatal(err)
		}
	}
	w.Seed(switchRepo, map[string]string{
		".git":              "gitdir: elsewhere\n",
		pinFile:             `{"format":1,"rulebook":"` + pinned + `","source":"` + switchFrom + `","tags":["part:base"],"version":"0.9.0"}` + "\n",
		".gragas/lock.json": lockJSON(pinned, "0.9.0", digest.Prefixed(nil), "", fromHash),
	})
	return w, fromHash, toHash
}

// sumOf is the content hash a project pins the release tag of src by, the
// sum of its fetched copy, taken in a world of its own so the caller's cache
// holds nothing it did not place.
func sumOf(t *testing.T, src string, tag map[string]string) string {
	t.Helper()
	scratch := porttest.NewWorld(t)
	scratch.SeedRelease(src, "v0.9.0", tag)
	r := scratch.Ports().Remote
	copied, err := releasedRoot(t.Context(), scratch.Ports().Medium, src, "v0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Sum(t.Context(), copied)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// switchTo is a switch of switchWorld's project to target 0.9.0 of
// switchTarget at hash, over p, with a releases cache that would fetch.
func switchTo(t *testing.T, w *porttest.World, p port.Ports, target, hash string) (*model.Refusal, error) {
	t.Helper()
	ask := coreapi.SwitchAsk{Start: switchRepo, PinFile: pinFile, Rulebook: target, Source: switchTarget, Version: "0.9.0", ContentHash: hash,
		Project: coreapi.ProjectAsk{Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}}}
	_, r, err := coreapi.Switch(t.Context(), p, model.ChangeAsk{Command: "switch"}, ask)
	return r, err
}

// TestASwitchHoldsEachReleaseToTheRulebookItNames: the release the pin names
// and the target are each read and held to the rulebook named for it, the
// bundle's identity, not only to a source, a version and a content hash: a
// target whose bundle is another rulebook than the one typed, or a pinned
// release whose bundle is another than the pin's, ends refused, naming the
// field to hold. Risk: the map one rulebook publishes toward another applied
// to a third, re-keying waivers by it, and a pin planned to name a rulebook
// the release read is not.
func TestASwitchHoldsEachReleaseToTheRulebookItNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, pinned, renamed, target, says, hint string
	}{
		{name: "both held", pinned: "fixture-parent", renamed: "globex", target: "globex"},
		{name: "a target of another rulebook", pinned: "fixture-parent", target: "globex",
			says: "the target read for globex 0.9.0 is the rulebook fixture-parent", hint: "hold the switch's content hash to the content hash the maintainer of globex"},
		{name: "a pinned release of another rulebook", pinned: "acme", renamed: "globex", target: "globex",
			says: "the release read for acme 0.9.0 is the rulebook fixture-parent", hint: "put .gragas/lock.json back as it was committed, or ask the maintainer of acme"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, _, toHash := switchWorld(t, tc.pinned, tc.renamed, true)
			r, err := switchTo(t, w, w.Ports(), tc.target, toHash)
			switch {
			case err != nil:
				t.Fatalf("got %v, want the switch read or refused", err)
			case tc.says == "" && r != nil:
				t.Fatalf("got refused: %s (%s), want the switch read", r.Observed(), r.Hint())
			case tc.says != "" && (r == nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), tc.says) || !strings.HasPrefix(r.Hint(), tc.hint)):
				t.Fatalf("got %+v, want refused saying %q with %q", r, tc.says, tc.hint)
			}
		})
	}
}

// TestASwitchFetchesNothing: a switch reads the target from the cache
// alone, even given a releases cache that would fetch: a target the cache
// does not hold ends the plan not ready, naming the release, and the remote
// is asked for no fetch, since a fetch writes the cache. (A pinned release
// the cache lacks stops the project's load before.) Risk: a plan that
// writes, fetching a release no one said yes to.
func TestASwitchFetchesNothing(t *testing.T) {
	t.Parallel()
	w, _, toHash := switchWorld(t, "fixture-parent", "globex", false)
	n := 0
	p := w.Ports()
	p.Medium = fetchCount{Medium: p.Medium, n: &n}
	r, err := switchTo(t, w, p, "globex", toHash)
	if r != nil || err == nil || !strings.Contains(err.Error(), "is not in the releases cache") || !strings.Contains(err.Error(), "release 0.9.0 of globex") {
		t.Fatalf("got %+v, %v; want not ready, naming the release the cache does not hold", r, err)
	}
	if n != 0 {
		t.Errorf("the switch asked for %d fetches, want none", n)
	}
}
