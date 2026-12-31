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
	for name, c := range map[string]struct {
		from    string
		refused bool
	}{
		"a rule with no layer":             {"", false},
		"a rule from the base":             {"base", false},
		"a rule from a layer the base has": {"under", false},
		"a rule from another layer":        {"other", true},
	} {
		err := fromLayers([]model.Rule{{ID: "std.a", From: c.from}}, "base", below)
		if (err != nil) != c.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
}
