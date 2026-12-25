package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: a mistyped tag of a pin is read as one the rulebook has, so
// the rules it should bring are silently left out.
func TestAPinTagTheRulebookLacksIsRefused(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.x.1"}},
		Structure:  model.Structure{Layers: []model.Layer{{Parts: []model.Part{{Slug: "go"}}}}},
		Vocabulary: model.Vocabulary{Tags: []model.VocabularyTag{{ID: "pgx", Dimension: "library"}}}}
	loaded := func(tag string) project.Loaded {
		return project.Loaded{PinPath: ".gragas/pin.json", Pin: model.Pin{Tags: []string{"part:go", tag}}}
	}
	if err := bundleReady(book, loaded("library:pgx")); err != nil {
		t.Errorf("a tag the release has: %v", err)
	}
	err := bundleReady(book, loaded("library:pxg"))
	if !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), "library:pxg") {
		t.Errorf("a tag the release lacks: %v", err)
	}
}
