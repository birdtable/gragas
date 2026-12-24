package coreapi

import (
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// unfilled refuses e where a binding behind it leaves a place for a project to
// fill, and nobody filled it: the plugin would be given a null, or a value that
// is the project's to say. A null in the options with no place for it, or
// inside the value, is refused the same way.
func unfilled(tool string, e link.Entry) error {
	all := []model.Binding{e.Binding}
	for _, b := range e.Bound {
		all = append(all, b.Binding)
	}
	for _, b := range all {
		key := tool + ": " + b.Key
		if b.Fills != nil {
			places, ok := b.Fills.(map[string]any)
			if !ok {
				return fmt.Errorf("%s has places that nobody filled, so no preset is written", key)
			}
			if ats := slices.Sorted(maps.Keys(places)); len(ats) > 0 {
				return fmt.Errorf("%s has the place %v at %s, which nobody filled, so no preset is written", key, places[ats[0]], ats[0])
			}
		}
		if holdsNull(b.Options) {
			return fmt.Errorf("%s has a null in its options and no place for it, so no preset is written", key)
		}
		if holdsNull(b.Value) {
			return fmt.Errorf("%s has a null in its value, so no preset is written", key)
		}
	}
	return nil
}

// holdsNull says whether a null stands anywhere in v, which is not itself nil.
func holdsNull(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		for _, in := range v {
			if in == nil || holdsNull(in) {
				return true
			}
		}
	case []any:
		for _, in := range v {
			if in == nil || holdsNull(in) {
				return true
			}
		}
	}
	return false
}
