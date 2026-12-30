package project

import (
	"reflect"
	"strings"
	"testing"
)

// TestAPlainMappingIsMaskedInItsKeysAndValues: each word of a plain mapping is
// masked, however deep, in a mapping of its own; the one given stays.
func TestAPlainMappingIsMaskedInItsKeysAndValues(t *testing.T) {
	t.Parallel()
	of := func(word string) any {
		return []any{map[string]any{word: "a", "b": map[string]any{"c": []any{word, 1.5, nil, true}}}}
	}
	given := of("zorbquux")
	got := MaskedWhole(given, func(s string) string { return strings.ReplaceAll(s, "zorbquux", "<name>") })
	if !reflect.DeepEqual(got, of("<name>")) {
		t.Errorf("masked as %v, want %v", got, of("<name>"))
	}
	if !reflect.DeepEqual(given, of("zorbquux")) {
		t.Errorf("the mapping given is now %v", given)
	}
}
