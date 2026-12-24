package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// parentLayer is the parent's release as a layer of a chain: its name, and the
// rules it holds with the bindings it released, as values (A10). Each binding
// is copied whole, and no decision is made on one here: the contract marks a
// binding's fields deciding for what an overlay's binding is held to (S70),
// and link's Tighten is what compares them. A rule's strength is display
// only, copied for the standing a plan prints and never compared.
func parentLayer(name string, released []model.Rule) model.ChainLayer {
	rules := make([]model.Rule, 0, len(released))
	for _, r := range released {
		rules = append(rules, model.Rule{ID: r.ID, Status: r.Status, Strength: r.Strength, Bindings: r.Bindings})
	}
	return model.ChainLayer{Name: name, Book: model.Book{Identity: model.RulebookIdentity{Name: name}, Rules: rules}}
}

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
