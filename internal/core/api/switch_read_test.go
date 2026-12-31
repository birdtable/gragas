package coreapi_test

import (
	"context"
	"strings"
	"testing"
	"time"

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
func switchWorld(t *testing.T, pinned, renamed string, target bool, arrived ...func(string) string) (w *porttest.World, fromHash, toHash string) {
	t.Helper()
	w = porttest.NewWorld(t)
	readStandIns(w)
	w.SeedAssets(realContractSchemas(t))
	w.SeedSchemas("v3/document-changelog.schema.json", "v3/history.schema.json")
	bundle := withThePart(t, standIn(t))
	fromTag, _ := parentRelease(bundle)
	if renamed != "" {
		bundle = strings.Replace(bundle, `"name": "fixture-parent"`, `"name": "`+renamed+`"`, 1)
	}
	for _, edit := range arrived {
		bundle = edit(bundle)
	}
	toTag, _ := parentRelease(bundle)
	fromHash, toHash = sumOf(t, switchFrom, fromTag), sumOf(t, switchTarget, toTag)
	w.SeedRelease(switchFrom, "v0.9.0", fromTag)
	w.SeedRelease(switchTarget, "v0.9.0", toTag)
	w.CommitTip(switchTarget, "withdrawn.json", jsonLine(noneOut))
	w.Instant(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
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
		pinFile:             onePin(`"name":"`+pinned+`","source":"`+switchFrom+`","version":"0.9.0"`, `"part:base"`),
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
	_, r, err := coreapi.Switch(t.Context(), p, model.ChangeAsk{Command: "switch", Applies: "switch --apply", Who: testWho, Run: "run-1"}, ask)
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

// TestASwitchFetchesItsTargetIntoTheCacheAlone: a switch asks the medium for the
// target once and for no other release, whether it is planned or refused over
// its content hash, and the project is as it was. Risk: a plan that writes the
// project, or a release left that is fetched anew under another copy's sum.
func TestASwitchFetchesItsTargetIntoTheCacheAlone(t *testing.T) {
	t.Parallel()
	w, fromHash, toHash := switchWorld(t, "fixture-parent", "globex", false)
	for _, c := range []struct{ name, hash, says string }{
		{"another copy's hash", fromHash, "release 0.9.0 of globex: refused (hash-mismatch)"},
		{"its own hash", toHash, ""},
	} {
		n := 0
		p := w.Ports()
		p.Medium = fetchCount{Medium: p.Medium, n: &n}
		pin, _ := w.File(switchRepo, pinFile)
		lock, _ := w.File(switchRepo, lockPath)
		r, err := switchTo(t, w, p, "globex", c.hash)
		if err != nil || (r == nil) != (c.says == "") || !strings.Contains(said(r), c.says) {
			t.Fatalf("%s: got %s, %v; want %q", c.name, said(r), err, c.says)
		}
		if n != 1 {
			t.Errorf("%s: the switch asked for %d fetches, want the target's alone", c.name, n)
		}
		if now, _ := w.File(switchRepo, pinFile); now != pin {
			t.Errorf("%s: the pin is now\n%s", c.name, now)
		}
		if now, _ := w.File(switchRepo, lockPath); now != lock {
			t.Errorf("%s: the lock is now\n%s", c.name, now)
		}
	}
}

// TestASwitchPlanLeavesTheCachedCopyOfTheTargetsSource: the releases cache holds
// the target's source at the version the project leaves, fetched for another
// project. A switch planned over a target that withdraws a release asks nothing
// of that version, and the copy is still there. Risk: another project's good
// copy discarded as a mismatch of this one's lock.
func TestASwitchPlanLeavesTheCachedCopyOfTheTargetsSource(t *testing.T) {
	t.Parallel()
	other := upRelease(t, "1.0.0")
	sum := porttest.TreeSum(other)
	s := swProject{withdrawn: "format: 1\nwithdrawn:\n  - release: 1.5.0\n    reason: a bad rule\n    date: 2026-11-20\n",
		plant: func(w *porttest.World) { w.SeedFolderRelease(swSource, "v1.0.0", other) }}
	w := s.world(t)
	fetchedFrom(t, w, swSource, sum)
	if _, r, err := s.over(t, w.Ports(), w); r != nil || err != nil {
		t.Fatalf("got %s, %v; want a plan", said(r), err)
	}
	n := 0
	p := w.Ports()
	p.Medium = fetchCount{Medium: p.Medium, n: &n}
	want := release.Want{Source: swSource, Version: "1.0.0", ContentHash: sum}
	if _, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, releasesCache, want, nil); err != nil || n != 0 {
		t.Errorf("after the plan the copy is read with %d fetches, %v; want it still cached", n, err)
	}
}
