package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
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

// attach puts each released binding on the rule it binds, at its place in rules.
func attach(rules []model.Rule, at map[model.RuleID]int, released []mc.Binding) {
	for _, b := range released {
		id, bound := bindingOf(b)
		if i, ok := at[id]; ok {
			rules[i].Bindings = append(rules[i].Bindings, bound)
		}
	}
}

// bindingOf is a released binding as a model binding, and the rule it binds.
func bindingOf(b mc.Binding) (model.RuleID, model.Binding) {
	return model.RuleID(b.Rule), model.Binding{
		Tool: string(b.Tool), Target: model.TargetType(b.TargetType), Key: string(b.Key), Value: plain(b.Value),
		Options: options(b.Options), Severity: model.Severity(b.Severity), Rung: model.Rung(b.Rung),
		RunPoint: model.RunPoint(b.RunPoint), Remedy: string(b.Remedy), Pair: number(b.Pair), PairPath: string(b.PairPath),
		Tightens: tightens(b.Tightens), Reason: reasonOf(b.Reason), Checker: checkerOf(b.Checker),
		Owner: ownerOf(b.Owner),
	}
}

func ownerOf(o *mc.BindingOwner) *model.BindingOwner {
	if o == nil {
		return nil
	}
	out := &model.BindingOwner{What: string(o.What)}
	if o.Place != nil {
		out.Place = string(*o.Place)
	}
	if o.Per != nil {
		out.Per = string(*o.Per)
	}
	return out
}

func checkerOf(c *mc.Slug) string {
	if c == nil {
		return ""
	}
	return string(*c)
}

func reasonOf(t *mc.Text) string {
	if t == nil {
		return ""
	}
	return string(*t)
}

func number(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func tightens(id *mc.ID) model.RuleID {
	if id == nil {
		return ""
	}
	return model.RuleID(*id)
}

func options(o canon.Object) map[string]any {
	m, ok := plain(o).(map[string]any)
	if !ok || len(m) == 0 {
		return nil
	}
	return m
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
