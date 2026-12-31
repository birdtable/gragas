package model

import (
	"fmt"
	"slices"
)

// SameRule is whether a and b are one rule. The rulebook a rule was born in is
// for showing and tells no two apart, and neither does the mark on a binding
// whose check a release took from a base, which the base's own release has not.
func SameRule(a, b Rule) bool {
	if !samePointed(a.Scope, b.Scope) || !samePointed(a.Reasoning, b.Reasoning) ||
		!samePointed(a.Relations, b.Relations) || !samePointed(a.Replaces, b.Replaces) ||
		!slices.EqualFunc(a.Bindings, b.Bindings, sameBound) {
		return false
	}
	a.From, b.From = "", ""
	a.Scope, a.Reasoning, a.Relations, a.Replaces, a.Bindings = nil, nil, nil, nil, nil
	b.Scope, b.Reasoning, b.Relations, b.Replaces, b.Bindings = nil, nil, nil, nil, nil
	return fmt.Sprintf("%#v", a) == fmt.Sprintf("%#v", b)
}

// sameBound is whether a and b are one binding of a rule.
func sameBound(a, b Binding) bool {
	if !sameValue(a.Value, b.Value) || !sameValue(a.Fills, b.Fills) || !sameValue(a.Options, b.Options) ||
		!samePointed(a.Owner, b.Owner) {
		return false
	}
	a.Value, a.Fills, a.Options, a.Owner, a.Taken = nil, nil, nil, nil, false
	b.Value, b.Fills, b.Options, b.Owner, b.Taken = nil, nil, nil, nil, false
	return fmt.Sprintf("%#v", a) == fmt.Sprintf("%#v", b)
}

// samePointed is whether a and b both point to nothing, or to two that are
// written alike. What it is asked of holds no pointer, map or any of its own.
func samePointed[T any](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return fmt.Sprintf("%#v", *a) == fmt.Sprintf("%#v", *b)
}

// sameValue is whether a and b are one value of a binding, of one type. A value
// of a kind no rulebook holds is the same as nothing, so both rules stand.
func sameValue(a, b any) bool {
	switch x := a.(type) {
	case nil, bool, string, int, int64, float64:
		return a == b
	case []any:
		y, ok := b.([]any)
		return ok && slices.EqualFunc(x, y, sameValue)
	case map[string]any:
		y, ok := b.(map[string]any)
		return ok && sameMembers(x, y)
	}
	return false
}

func sameMembers(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for key, v := range a {
		if other, held := b[key]; !held || !sameValue(v, other) {
			return false
		}
	}
	return true
}
