package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestABookNamingABaseItsLayersDoNotHoldIsRefused: a book that names a base
// passes only when a layer holds that base by its name, version and
// fingerprint.
//
// Risk: a rulebook is released, proven or passed without the base's rules.
func TestABookNamingABaseItsLayersDoNotHoldIsRefused(t *testing.T) {
	t.Parallel()
	named := &model.Base{Name: "company", Version: "1.0.0", Fingerprint: "t2:a"}
	other := model.Base{Name: "company", Version: "1.0.0", Fingerprint: "t2:b"}
	for name, c := range map[string]struct {
		id      model.RulebookIdentity
		refused bool
	}{
		"no base":          {model.RulebookIdentity{}, false},
		"its layers":       {model.RulebookIdentity{Base: named, Bases: []model.Base{*named}}, false},
		"no layers":        {model.RulebookIdentity{Base: named}, true},
		"another released": {model.RulebookIdentity{Base: named, Bases: []model.Base{other}}, true},
	} {
		if err := heldToBase(c.id); (err != nil) != c.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
}
