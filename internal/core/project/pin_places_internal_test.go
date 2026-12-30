package project

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestOnePlaceHoldsAtMostItsBoundOfTexts: a list of texts and a set of groups
// are each taken at the bound and refused one past it. Risk: a place without
// end is held and written again.
//
// boundary: maxPlaceItems
func TestOnePlaceHoldsAtMostItsBoundOfTexts(t *testing.T) {
	t.Parallel()
	list := func(n int) []any { return slices.Repeat([]any{"a"}, n) }
	groups := func(n int) map[string]any {
		out := map[string]any{}
		for i := range n {
			out["g"+strconv.Itoa(i)] = list(1)
		}
		return out
	}
	for name, c := range map[string]struct {
		value any
		want  string
	}{
		"texts at the bound":   {list(maxPlaceItems), ""},
		"texts past it":        {list(maxPlaceItems + 1), "its list is empty or too long"},
		"groups at the bound":  {groups(maxPlaceGroups), ""},
		"groups past it":       {groups(maxPlaceGroups + 1), "its groups are too many or none"},
		"a group's past it":    {map[string]any{"g": list(maxPlaceItems + 1)}, "its list is empty or too long"},
		"a group's at the cap": {map[string]any{"g": list(maxPlaceItems)}, ""},
	} {
		if got := placeValueFault(c.value); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// TestAPlacesTextIsAsLongAsItsBoundAtMost: a text is taken at the bound and
// refused one byte past it. Risk: a text without end is held and written again.
//
// boundary: maxPlaceText
func TestAPlacesTextIsAsLongAsItsBoundAtMost(t *testing.T) {
	t.Parallel()
	if got := textFault(strings.Repeat("a", maxPlaceText)); got != "" {
		t.Errorf("at the bound: %q", got)
	}
	if got := textFault(strings.Repeat("a", maxPlaceText+1)); got != "is too long" {
		t.Errorf("one past the bound: %q", got)
	}
}
