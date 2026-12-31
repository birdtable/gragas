package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: the join judged by its first rulebook alone.
func TestAJoinWithAPrivateRulebookHoldsItsTexts(t *testing.T) {
	t.Parallel()
	book := model.Book{Others: map[string]model.RulebookIdentity{"second": {Private: true}}}
	var l project.Loaded
	if !textsHeld(l, book) {
		t.Error("a private rulebook beside a public first one: its texts are not held")
	}
	if l.Pin.Private = true; textsHeld(l, book) {
		t.Error("a pin marked private is held back from its texts")
	}
}
