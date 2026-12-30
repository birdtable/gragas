package main

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheTablesRefuseWhatTheirColumnsAndKeysDoNotTake: what no loader check
// asks, since a column's check or a table's key refuses it, is refused all the
// same. A rulebook named gragas loads: the name the engine's check ids start
// with is kept from rule ids and parts alone. Risk: a binding says why it is
// off while it is on, or what it misses while it checks nothing, or a slug
// stands for two decisions or two sources, or an id for two tags or two terms,
// and the rulebook loads.
func TestTheTablesRefuseWhatTheirColumnsAndKeysDoNotTake(t *testing.T) {
	t.Parallel()
	on := bindingRows(`"severity":"error","misses":"a case"`)
	for name, c := range map[string]struct{ held, broken storeRows }{
		"a reason at severity error": {on, bindingRows(`"severity":"error","reason":"slow"`)},
		"an empty reason":            {on, bindingRows(`"severity":"off","reason":""`)},
		"misses on an entry off":     {on, bindingRows(`"severity":"off","reason":"slow","misses":"a case"`)},
		"an empty misses":            {on, bindingRows(`"severity":"error","misses":""`)},
		"a decision's slug twice":    {storeRows{"decisions": {heldDecision}}, storeRows{"decisions": {heldDecision, heldDecision}}},
		"a source's slug twice":      {storeRows{"sources": {heldSource}}, storeRows{"sources": {heldSource, heldSource}}},
		"a tag twice":                {storeRows{"tags": {heldPart}}, storeRows{"tags": {heldPart, strings.Replace(heldPart, `"x"`, `"y"`, 1)}}},
		"a term twice":               {storeRows{"terms": {heldTerm}}, storeRows{"terms": {heldTerm, strings.Replace(heldTerm, `"x"`, `"y"`, 1)}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := loadRows(t, coreapi.OneRuleAKey(), c.held); err != nil {
				t.Fatalf("the sound rows: %v", err)
			}
			if err := loadRows(t, coreapi.OneRuleAKey(), c.broken); !errors.Is(err, port.ErrRulebookRefused) {
				t.Fatalf("the broken rows: %v, want a refusal", err)
			}
		})
	}
	named := strings.Replace(heldRulebook, `"name":"book"`, `"name":"`+model.EnginePart+`"`, 1)
	for _, c := range loaderChecks(t) {
		if err := loadRows(t, c, storeRows{"rulebook": {named}}); err != nil {
			t.Errorf("a rulebook named %s: %v", model.EnginePart, err)
		}
	}
}
