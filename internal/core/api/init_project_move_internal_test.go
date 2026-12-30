package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestOnlyANamedDimensionIsHeldToThePin: a tag of a dimension the command does
// not name is no difference from the pin, and no line removes it.
// Risk: a move refused over a tag the command left alone.
func TestOnlyANamedDimensionIsHeldToThePin(t *testing.T) {
	t.Parallel()
	typed := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	asTyped := func(text string) string { return text }
	pin := model.Pin{Tags: []string{"part:base", "language:go", "library:charts"}}
	f := ProjectInit{Parts: []string{"base"}, Others: []string{"language:go"}}
	if other := f.otherThan(pin); slices.Contains(other, "--tags") || tagWays(f, pin, typed, asTyped) != "" {
		t.Errorf("says other with %v%s", other, tagWays(f, pin, typed, asTyped))
	}
	f.Others = []string{"language:ts"}
	const want = "; another tag is changed by gragas tags add language:ts and gragas tags remove language:go"
	if other := f.otherThan(pin); !slices.Contains(other, "--tags") || tagWays(f, pin, typed, asTyped) != want {
		t.Errorf("says other with %v%s", other, tagWays(f, pin, typed, asTyped))
	}
}
