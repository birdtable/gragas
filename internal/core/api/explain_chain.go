package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
)

// ValueOf is the value text writes as JSON, in the types encoding/json gives
// an any, so a number is a float64. The error is canon.Decode's refusal.
func ValueOf(text string) (any, error) {
	v, err := canon.Decode([]byte(text))
	if err != nil {
		return nil, fmt.Errorf("a value written as JSON: %w", err)
	}
	return floating(v), nil
}

// floating is v as plain gives it, with every number a float64.
func floating(v canon.Value) any {
	switch x := v.(type) {
	case canon.Int:
		return float64(x)
	case canon.Array:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = floating(e)
		}
		return out
	case canon.Object:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = floating(e)
		}
		return out
	}
	return plain(v)
}

// plain is a canon value as the plain Go value a binding holds: nil for none.
func plain(v canon.Value) any {
	switch x := v.(type) {
	case canon.Bool:
		return bool(x)
	case canon.Int:
		return int(x)
	case canon.Float:
		return float64(x)
	case canon.String:
		return string(x)
	case canon.Array:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plain(e)
		}
		return out
	case canon.Object:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = plain(e)
		}
		return out
	}
	return nil
}
