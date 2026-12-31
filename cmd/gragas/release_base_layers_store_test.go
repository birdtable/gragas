package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheLayersBelowARulebookAreHeld: a rulebook that lists the layers below it
// loads with seven, and is refused with an eighth, with itself among them, and
// with no base. Planted failure: no check, so a chain has no bottom.
func TestTheLayersBelowARulebookAreHeld(t *testing.T) {
	t.Parallel()
	layer := func(name string) string {
		return `{"other_rulebook":"` + name + `","version":"1.0.0","fingerprint":"` + heldHash + `"}`
	}
	var seven []string
	for i := range 7 {
		seven = append(seven, layer(fmt.Sprintf("layer-%d", i)))
	}
	rows := func(base string, below ...string) storeRows {
		out := storeRows{"rulebook": {heldRulebook}}
		if len(below) > 0 {
			out["rulebook_bases"] = below
		}
		if base != "" {
			out["rulebook_base"] = []string{strings.TrimSuffix(layer(base), "}") + `,"publishers":[]}`}
		}
		return out
	}
	for _, c := range []struct {
		check        string
		held, broken storeRows
	}{
		{"a rulebook that lists the layers below it names a base", rows("layer-0", seven[0]), rows("", seven[0])},
		{"a rulebook is no layer below itself", rows("layer-0", seven...), rows("layer-0", seven[0], layer("book"))},
		{"a rulebook is no layer below itself", rows("layer-0"), rows("book")},
		{"a rulebook stands on at most seven layers", rows("layer-0", seven...), rows("layer-0", append(slices.Clone(seven), layer("layer-7"))...)},
	} {
		at := slices.IndexFunc(contract.TableChecks(), func(k port.TableCheck) bool { return k.Name == c.check })
		if at < 0 {
			t.Fatalf("no check %q", c.check)
		}
		check := contract.TableChecks()[at]
		if err := loadRows(t, check, c.held); err != nil {
			t.Errorf("%s: the sound rows: %v", c.check, err)
		}
		if err := loadRows(t, check, c.broken); !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), c.check) {
			t.Errorf("%s: the broken rows: %v, want a refusal naming the check", c.check, err)
		}
	}
}
