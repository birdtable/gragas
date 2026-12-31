package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestABaseRuleIsFromItsBaseOrALayerItLists: where a rule of a base says it is
// from, the base lists. Risk: a rule passes for one of a layer that never held
// it, and an upgrade follows a line to it.
func TestABaseRuleIsFromItsBaseOrALayerItLists(t *testing.T) {
	t.Parallel()
	below := []model.Base{{Name: "under"}}
	for from, refused := range map[string]bool{"": false, "base": false, "under": false, "other": true} {
		err := fromLayers([]model.Rule{{ID: "std.a", From: from}}, "base", below)
		if (err != nil) != refused {
			t.Errorf("from %q: %v", from, err)
		}
	}
}
