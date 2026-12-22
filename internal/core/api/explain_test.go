package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestResolveReadsTheParentFromTheCacheAloneAndNamesThePinWhenItCannot:
// resolve writes nothing, so it fetches nothing (A10): an overlay whose
// parent the cache does not hold ends not ready naming the pin and the
// commands that fetch it, and the cache stays empty; once a fetch has kept
// the parent, the overlay is two layers, root first. With no cache folder,
// or no git, it ends not ready naming the pin. Risk: a chain that resolves
// one layer and says nothing of the parent it could not read, or a resolve
// that fetches.
func TestResolveReadsTheParentFromTheCacheAloneAndNamesThePinWhenItCannot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	ask := coreapi.ChainAsk{Cache: releasesCache, Contracts: w.Ports().Schema}
	_, err := coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "the parent fixture-parent 0.9.0 is not in the releases cache, and this command fetches nothing") {
		t.Errorf("an empty cache: err = %v, want not ready naming the pin and that resolve fetches nothing", err)
	}
	if cachedParent(t, w) {
		t.Fatal("resolve fetched the parent")
	}
	if _, err := release.Fetch(ctx, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, release.Want{Source: parentSource, Version: "0.9.0", ContentHash: standInHash(t)}, nil); err != nil {
		t.Fatal(err)
	}
	r, err := coreapi.ResolveChain(ctx, w.Ports(), root, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.Resolved.Layers, ","); got != "fixture-parent,house" {
		t.Errorf("layers = %q, want the parent then the overlay", got)
	}
	none, nroot := completed(t)
	noGit, groot := completed(t)
	noGit.RemoteMissing()
	for name, tc := range map[string]struct {
		w    *porttest.World
		root model.Root
		ask  coreapi.ChainAsk
	}{
		"no cache folder": {none, nroot, coreapi.ChainAsk{Contracts: none.Ports().Schema}},
		"no git":          {noGit, groot, coreapi.ChainAsk{Cache: releasesCache, Contracts: noGit.Ports().Schema}},
	} {
		_, err = coreapi.ResolveChain(ctx, tc.w.Ports(), tc.root, tc.ask)
		var parent *coreapi.ParentError
		if !errors.As(err, &parent) || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "parent not fetched: fixture-parent 0.9.0") {
			t.Errorf("%s: err = %v, want not ready naming the pin", name, err)
		}
	}
}

// TestExplainSaysWhatHoldsARuleByItsIdAndAnUnknownOneIsNamed: a rule asked by
// its id is explained, and one the rulebook does not hold is an UnknownRule.
func TestExplainSaysWhatHoldsARuleByItsIdAndAnUnknownOneIsNamed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	e, err := coreapi.ExplainRule(ctx, w.Ports(), root, "go.errors.1", coreapi.ExplainAsk{})
	if err != nil || len(e.Rules) != 1 || string(e.Rules[0].Rule) != "go.errors.1" {
		t.Fatalf("explained %+v, err %v", e, err)
	}
	_, err = coreapi.ExplainRule(ctx, w.Ports(), root, "go.nothing.9", coreapi.ExplainAsk{})
	if _, ok := errors.AsType[*coreapi.UnknownRule](err); !ok {
		t.Errorf("err = %v, want an UnknownRule", err)
	}
}

// completed is overlayWorld's book at the root of its own folder, with the
// layout file its structure names, which the world lacks, so the rulebook reads
// whole where the commands read it. The parent's source holds the stand-in's
// release, and the releases cache holds nothing until a run fetches it.
func completed(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	tag, _ := parentRelease(standIn(t))
	return completedWith(t, tag)
}

// completedWith is completed with tag as the files of the parent's release,
// whatever content hash they have: the identity is held to the stand-in's.
func completedWith(t *testing.T, tag map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	return completedHolding(t, tag, nil)
}

// completedHolding is completedWith with the files of extra seeded in the
// rulebook beside the rest, a state file a test holds before the run.
func completedHolding(t *testing.T, tag, extra map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	seedPlanned(w)
	w.SeedSchemas(append(allSchemas(), "v3/exclusions.schema.json", "v2/document-bundle.schema.json")...)
	w.SeedAssets(realContractSchemas(t))
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	files := map[string]string{
		"rulebook.yaml": overlayIdentity(standInHash(t)), "structure.yaml": ruleStructure,
		"language/go/rules/errors.yaml": bookRules, "language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	}
	maps.Copy(files, extra)
	root := w.Seed("book", files)
	w.Seed(releasesCache, nil)
	w.SeedRelease(parentSource, parentTag, tag)
	return w, root
}
