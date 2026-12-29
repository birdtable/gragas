package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
)

// MaskedWhole is v, a value read from a file, with mask over each of its words,
// for a caller to write out: a word is masked before it is escaped.
func MaskedWhole(v any, mask func(string) string) any { return reprMasked(v, mask) }

// reprMasked is v with mask over each of its words, the keys too.
func reprMasked(v any, mask func(string) string) any {
	switch t := v.(type) {
	case string:
		return mask(t)
	case ordered.Timestamp:
		return ordered.Timestamp(mask(string(t)))
	case []string:
		out := make([]string, len(t))
		for i, e := range t {
			out[i] = mask(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = reprMasked(e, mask)
		}
		return out
	case *ordered.Map:
		out := ordered.NewMap(t.Line)
		for _, k := range t.Keys() {
			out.Set(mask(k), reprMasked(t.Val(k), mask), 0)
		}
		return out
	case map[string]any:
		// in the order of the keys: two of them may be masked to one word
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		out := make(map[string]any, len(t))
		for _, k := range keys {
			out[mask(k)] = reprMasked(t[k], mask)
		}
		return out
	}
	return v
}
