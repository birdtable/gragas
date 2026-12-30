package project

// The preset an explain index keeps: each entry of the book's resolved chain
// with the fields link.Observe reads, so a warm explain names an observation
// without opening the bundle. It is built with the rows, from the same
// resolved chain, and keyed by what keys them (BookKey): an exclusion's
// overlay and decision are inside the book the key names, never copied under
// another.

import (
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// IndexBinding is one entry of the resolved preset, with where it came from.
type IndexBinding struct {
	// Rule is the rule that holds the entry, as its layer wrote the id.
	Rule string
	// Tool, Target, Key, Severity, Value and Options are the binding's own.
	// Value and Options are plain values, nil for none.
	Tool, Target, Key, Severity string
	Value, Options              any
	// Layer and Decision are the provenance of the entry.
	Layer, Decision string
	// Excluded says an overlay dropped the rule that holds the entry; Overlay
	// and Dropped are then the overlay and the decision that dropped it.
	Excluded         bool
	Dropped, Overlay string
}

// presetOf is the index's preset of book over its resolved chain: every
// entry in the chain's order, an excluded one with the exclusion that
// dropped its rule, read from the book's own standing exclusions.
func presetOf(book model.Book, resolved model.Resolved) []IndexBinding {
	out := make([]IndexBinding, 0, len(resolved.Entries))
	for _, e := range resolved.Entries {
		b := IndexBinding{Rule: string(e.Rule), Tool: e.Binding.Tool, Target: string(e.Binding.Target), Key: e.Binding.Key,
			Severity: string(e.Binding.Severity), Value: e.Binding.Value, Options: optionsOf(e.Binding.Options),
			Layer: e.Layer, Decision: e.Decision}
		if e.How == model.ResolvedExcluded {
			b.Excluded = true
			for _, x := range book.Exclusions {
				if x.Lifted == nil && x.Rule == e.Rule {
					b.Overlay, b.Dropped = x.Overlay, x.Decision
				}
			}
			b.Decision = ""
		}
		out = append(out, b)
	}
	return out
}

// optionsOf is options as a plain value, nil for none.
func optionsOf(o map[string]any) any {
	if len(o) == 0 {
		return nil
	}
	return o
}

// PresetEntries is the index's preset as link.Observe takes it.
func (i Index) PresetEntries() []model.PresetEntry {
	status := map[string]model.Status{}
	for _, r := range i.Rows {
		status[r.ID] = model.Status(r.Standing)
	}
	active := map[[3]string]bool{} // by tool, target and key, as a build settles an entry
	for _, b := range i.Preset {
		if !b.Excluded && status[b.Rule] == model.Active {
			active[[3]string{b.Tool, b.Target, b.Key}] = true
		}
	}
	out := make([]model.PresetEntry, 0, len(i.Preset))
	for _, b := range i.Preset {
		var opts map[string]any
		if m, ok := b.Options.(map[string]any); ok {
			opts = m
		}
		e := model.PresetEntry{
			Binding: model.Binding{Tool: b.Tool, Target: model.TargetType(b.Target), Key: b.Key, Severity: model.Severity(b.Severity),
				Value: b.Value, Options: opts},
			Layer: b.Layer, Decision: b.Decision,
			Trial: status[b.Rule] == model.Trial && !active[[3]string{b.Tool, b.Target, b.Key}],
		}
		if b.Excluded {
			e.Excluded = &model.ExcludedBy{Overlay: b.Overlay, Decision: b.Dropped}
		}
		out = append(out, e)
	}
	return out
}

// canonOf is a plain value as a canon value. A kind the preset never holds
// gives false, so an index that held one is not written whole.
func canonOf(v any) (canon.Value, bool) {
	switch x := v.(type) {
	case nil:
		return canon.Null{}, true
	case bool:
		return canon.Bool(x), true
	case string:
		return canon.String(x), true
	case int:
		return canon.Int(x), true
	case int64:
		return canon.Int(x), true
	case float64:
		if x == float64(int64(x)) {
			return canon.Int(int64(x)), true
		}
		return canon.Float(x), true
	case []any:
		a := canon.Array{}
		for _, e := range x {
			c, ok := canonOf(e)
			if !ok {
				return nil, false
			}
			a = append(a, c)
		}
		return a, true
	case map[string]any:
		o := canon.Object{}
		for k, e := range x {
			c, ok := canonOf(e)
			if !ok {
				return nil, false
			}
			o[k] = c
		}
		return o, true
	}
	return nil, false
}

// plainOf is a canon value as the plain value link.Observe compares: a whole
// number is an int64, as the plugin's own are read.
func plainOf(v canon.Value) any {
	switch x := v.(type) {
	case canon.Bool:
		return bool(x)
	case canon.String:
		return string(x)
	case canon.Int:
		return int64(x)
	case canon.Float:
		return float64(x)
	case canon.Array:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plainOf(e)
		}
		return out
	case canon.Object:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = plainOf(e)
		}
		return out
	}
	return nil
}
