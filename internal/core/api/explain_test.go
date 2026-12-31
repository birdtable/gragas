package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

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
// rulebook beside the rest, a state file a test holds before the run, and the
// book changed by edit.
func completedHolding(t *testing.T, tag, extra map[string]string, edit ...func(*model.Book)) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/exclusions.schema.json")...)
	readStandIns(w)
	w.SeedAssets(realContractSchemas(t))
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	w.ReadTables(coreapi.LoadQueries())
	files := overlayFiles(standInHash(t), edit...)
	maps.Copy(files, extra)
	root := w.Seed("book", files)
	w.Seed(releasesCache, nil)
	w.SeedRelease(parentSource, parentTag, tag)
	return w, root
}
