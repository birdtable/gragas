package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releaseAsk reads the releases of w's cache, fetching what it lacks.
func releaseAsk(w *porttest.World) coreapi.Releases {
	return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true, Again: "gragas release"}
}

// houseBook is a book with a rule map toward each of toward, pinned at 0.9.0
// of the stand-in's source and held to hash.
func houseBook(hash string, toward ...string) model.Book {
	b := model.Book{Identity: model.RulebookIdentity{Name: "house"}}
	for _, name := range toward {
		b.RuleMaps = append(b.RuleMaps, model.RuleMapDecl{Format: 3, Toward: name, Version: "0.9.0", Source: parentSource, Fingerprint: model.Digest(hash)})
	}
	return b
}

// TestARuleMapTowardARulebookIsReadAsItsPinSaysAndRefusedUnlessHeld: the
// toward-rulebook is read from the release the map names, through the
// pinned-release path, so a fingerprint that is not the release's is refused,
// and so is a map toward a name the release does not have.
// Planted failure: the release's name not compared with the map's.
func TestARuleMapTowardARulebookIsReadAsItsPinSaysAndRefusedUnlessHeld(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, _ := completed(t)
	_, hash := parentRelease(standIn(t))
	toward, err := coreapi.TowardBooks(ctx, w.Ports(), releaseAsk(w), houseBook(hash, parentSource))
	if err != nil {
		t.Fatal(err)
	}
	if len(toward) != 1 || toward[0].Book.Identity.Name != parentSource {
		t.Errorf("toward = %+v, want the mapped rulebook", toward)
	}

	_, err = coreapi.TowardBooks(ctx, w.Ports(), releaseAsk(w), houseBook(hash, "other-book"))
	ref, ok := errors.AsType[*release.Refusal](err)
	if !ok || !strings.Contains(ref.Msg, "is the rulebook "+parentSource) || !strings.Contains(ref.Hint, "rulemap/other-book.json: fingerprint") {
		t.Errorf("a map toward another name: %+v (%v), want it refused naming both", ref, err)
	}

	bw, _ := completed(t)
	_, err = coreapi.TowardBooks(ctx, bw.Ports(), releaseAsk(bw), houseBook("sha256:"+strings.Repeat("0", 64), parentSource))
	if err == nil || !strings.Contains(err.Error(), parentSource) {
		t.Errorf("a fingerprint that is not the release's: err = %v, want a refusal", err)
	}
}
