package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releaseAsk reads the releases of w's cache, fetching what it lacks.
func releaseAsk(w *porttest.World) coreapi.Releases {
	return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true, Again: "gragas release"}
}

// houseBook is a book that is an overlay of the stand-in parent, held to hash,
// with a rule map toward each of toward.
func houseBook(hash string, toward ...string) model.Book {
	b := model.Book{Identity: model.RulebookIdentity{Name: "house", Kind: model.KindOverlay,
		Extends: &model.Extends{Rulebook: parentSource, Version: "0.9.0", ContentHash: model.Digest(hash)}}}
	for _, name := range toward {
		b.RuleMaps = append(b.RuleMaps, model.RuleMapDecl{Format: 3, Toward: name})
	}
	return b
}

// TestARuleMapTowardARulebookIsReadAsAPinnedReleaseIsAndRefusedUnlessHeld:
// the toward-rulebook is read through the pinned-release path from the
// cache, so a digest that does not match is refused; one rulebook.yaml pins
// no name for is refused as not held, naming the pin to add.
func TestARuleMapTowardARulebookIsReadAsAPinnedReleaseIsAndRefusedUnlessHeld(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, _ := completed(t)
	_, hash := parentRelease(standIn(t))
	toward, err := coreapi.TowardBooks(ctx, w.Ports(), releaseAsk(w), houseBook(hash, parentSource, parentSource))
	if err != nil {
		t.Fatal(err)
	}
	if len(toward) != 1 || toward[0].Book.Identity.Name != parentSource {
		t.Errorf("toward = %+v, want the parent once", toward)
	}

	_, err = coreapi.TowardBooks(ctx, w.Ports(), releaseAsk(w), houseBook(hash, "other-book"))
	if err == nil || !strings.Contains(err.Error(), "not held") {
		t.Errorf("an unpinned toward: err = %v, want one saying it is not held", err)
	}

	bw, _ := completed(t)
	_, err = coreapi.TowardBooks(ctx, bw.Ports(), releaseAsk(bw), houseBook("sha256:"+strings.Repeat("0", 64), parentSource))
	if err == nil || !strings.Contains(err.Error(), parentSource) {
		t.Errorf("a digest that is not the release's: err = %v, want a refusal naming the pin", err)
	}
}
