package contract_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

func tagged(tags ...model.VocabularyTag) model.Bundle {
	b := termBundle(false)
	b.Book.Vocabulary.Tags = tags
	return b
}

// TestTheBundlesStructureIsBuiltFromTheTags: layers, parts, concerns and kinds
// are the tags of those dimensions, each placed by what it implies, listed as
// the vocabulary lists them and named by its id without its prefix. A part and a kind share a slug,
// and so do the concerns of two parts.
// Risk: a bundle built from the tables loses or misplaces a rule's place.
func TestTheBundlesStructureIsBuiltFromTheTags(t *testing.T) {
	t.Parallel()
	b := tagged(
		model.VocabularyTag{ID: "web", Dimension: "part", Description: "Web", Implies: []string{"code"}},
		model.VocabularyTag{ID: "web.errors", Dimension: "concern", Description: "Web errors", Implies: []string{"web"}},
		model.VocabularyTag{ID: "go.errors", Dimension: "concern", Description: "Go errors", Implies: []string{"go"}},
		model.VocabularyTag{ID: "go", Dimension: "part", Description: "Go", Implies: []string{"code"}},
		model.VocabularyTag{ID: "code", Dimension: "layer", Description: "Code"},
		model.VocabularyTag{ID: "kind.go", Dimension: "kind", Description: "A Go program"},
		model.VocabularyTag{ID: "ts", Dimension: "language", Description: "TypeScript"},
	)
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range doc.Structure.Layers {
		got = append(got, "layer "+string(l.Slug)+" "+string(l.Name))
	}
	for _, p := range doc.Structure.Parts {
		got = append(got, "part "+string(p.Layer)+"/"+string(p.Slug)+" "+string(p.Name))
		for _, c := range p.Concerns {
			got = append(got, "concern "+string(p.Slug)+"/"+string(c.Slug)+" "+string(c.Name))
		}
	}
	for _, k := range doc.Structure.Kinds {
		got = append(got, "kind "+string(k.Slug))
	}
	want := []string{"layer code Code", "part code/web Web", "concern web/errors Web errors", "part code/go Go", "concern go/errors Go errors", "kind go"}
	if !slices.Equal(got, want) {
		t.Errorf("structure %q, want %q", got, want)
	}
}

// TestATagWithNoPlaceInTheBundleIsRefused: each tag the bundle's shape has no
// place for is refused by name, never dropped.
// Risk: a release leaves a part of the rulebook out and says nothing.
func TestATagWithNoPlaceInTheBundleIsRefused(t *testing.T) {
	t.Parallel()
	concern := func(id string, implies ...string) model.VocabularyTag {
		return model.VocabularyTag{ID: id, Dimension: "concern", Description: id, Implies: implies}
	}
	_, err := contract.BundleDoc(tagged(
		model.VocabularyTag{ID: "code", Dimension: "layer", Description: "Code"},
		model.VocabularyTag{ID: "ops", Dimension: "layer", Description: "Ops"},
		model.VocabularyTag{ID: "go", Dimension: "part", Description: "Go", Implies: []string{"code"}},
		model.VocabularyTag{ID: "lost", Dimension: "part", Description: "Lost"},
		model.VocabularyTag{ID: "both", Dimension: "part", Description: "Both", Implies: []string{"code", "ops"}},
		model.VocabularyTag{ID: "cli", Dimension: "kind", Description: "Bare"},
		concern("go.loose"),
		concern("go.two", "go", "both"),
		concern("web.errors", "go"),
	))
	r, ok := errors.AsType[*contract.Refused](err)
	if !ok {
		t.Fatalf("BundleDoc: %v; want a refusal", err)
	}
	for _, want := range []string{
		"the part lost: it implies no layer", "the part both: it implies two layers", "the kind cli: its id does not begin",
		"the concern go.loose: it implies", "the concern go.two: it implies", "the concern web.errors: it implies",
	} {
		if !strings.Contains(r.Why, want) {
			t.Errorf("refusal %q; want %q in it", r.Why, want)
		}
	}
}
