package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAChangedPlaceChangesTheReference: with null standing at a filled spot,
// fills alone says which place is meant there, so it decides the reference and
// a cell proven for one place matches no other. Planted failure: fills left out
// of the reference reads a changed place as proven.
func TestAChangedPlaceChangesTheReference(t *testing.T) {
	t.Parallel()
	with := func(fills any) model.BindingRef {
		return model.Binding{Tool: "t", Key: "k", Options: map[string]any{"files": []any{nil}}, Fills: fills}.Ref("p.a.1")
	}
	core := with(map[string]any{"/files/0": "layers.core"})
	if core == with(map[string]any{"/files/0": "layers.domain"}) || core == with(nil) {
		t.Errorf("a changed place keeps the reference %v", core)
	}
}
