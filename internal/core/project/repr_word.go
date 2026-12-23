package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// reprWord is a whole value of a file, written as ordered.Repr writes it. It
// is kept as it was read, so it is judged for a secret and masked before it
// is escaped.
type reprWord struct{ v any }

func (w reprWord) String() string {
	if reprHidden(w.v) {
		return hiddenWord
	}
	return ordered.Repr(w.v)
}

func (w reprWord) masked(mask func(string) string) any {
	if reprHidden(w.v) {
		return w
	}
	out := reprWord{reprMasked(w.v, mask)}
	switch w.v.(type) {
	case []string, []any, *ordered.Map:
		// words may tell together what none tells alone: the whole, with
		// each word masked, is masked once more
		return mask(out.String())
	}
	return out
}

// reprHidden is whether v may hold a secret, in a key or a value however deep.
// A value of a type it does not know may, so it is not shown.
func reprHidden(v any) bool {
	secret := func(s string) bool { return model.SecretFault(s) != "" }
	switch t := v.(type) {
	case nil, bool, int, int64, float64:
		return false
	case string:
		return secret(t)
	case ordered.Timestamp:
		return secret(string(t))
	case []string:
		return slices.ContainsFunc(t, secret)
	case []any:
		return slices.ContainsFunc(t, reprHidden)
	case *ordered.Map:
		return slices.ContainsFunc(t.Keys(), func(k string) bool { return secret(k) || reprHidden(t.Val(k)) })
	}
	return true
}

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
