package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestSplitSwitchesKeepsAKeyOfBothValuesApart: an option bound false is one to
// switch as one bound true is, and a key bound each way is none.
// Risk: a false option never tried, or one switched by a guess.
func TestSplitSwitchesKeepsAKeyOfBothValuesApart(t *testing.T) {
	t.Parallel()
	var bindings []model.Binding
	for _, b := range []struct {
		key   string
		value any
	}{{"on", true}, {"off", false}, {"each", true}, {"each", false}, {"word", "x"}, {"off", false}} {
		bindings = append(bindings, model.Binding{Key: b.key, Value: b.value})
	}
	one, both := splitSwitches(bindings)
	if !slices.Equal(one, []string{"off", "on"}) || !slices.Equal(both, []string{"each"}) {
		t.Errorf("one way %q and both ways %q", one, both)
	}
}
