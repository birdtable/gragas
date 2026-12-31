package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// weigh is the check's audit.Weigh over the book's bindings: the word
// link.Observe gives the entry against the key as the preset sets it, every rule's options joined.
// Weaker is a finding, and so is a difference it gives no word to, since a
// rule that differs may be one that finds nothing.
func weigh(book model.Book, show func(string) string, judged func(model.RuleID) bool) audit.Weigh {
	return func(b audit.Binding, e plugin.Entry) (string, []string) {
		for _, r := range book.Rules {
			if string(r.ID) != b.Rule {
				continue
			}
			for _, bd := range r.Bindings {
				if bd.Rung >= model.MaxRung || bd.Tool != b.Tool || bd.Key != b.Key || !servedFor(b, bd) {
					continue
				}
				held, trial := behind(book, r.ID, b, bd, judged)
				got := link.Observe(bd.Tool, bd.Target, []plugin.Entry{e}, []model.PresetEntry{{Binding: link.Joined(bd, held), Trial: trial}}).Entries[0]
				switch {
				case got.Word == model.ObservedWeaker && !e.On:
					return b.Key + " is off", nil
				case got.Word == model.ObservedWeaker:
					return b.Key + " is weaker than the rulebook's rule", nil
				case got.Word == "":
					return b.Key + " differs from the rulebook's rule: " + show(got.Reason), nil
				}
				return "", refers(e)
			}
		}
		return b.Key + " has no binding to compare with", nil
	}
}

// refers is the rules the entry's body names under matches and does not
// define in its own utils.
func refers(e plugin.Entry) []string {
	out := matched(e.Value, matched(e.Options, nil))
	slices.Sort(out)
	out = slices.Compact(out)
	if o, ok := e.Options.(canon.Object); ok {
		if local, ok := o["utils"].(canon.Object); ok {
			out = slices.DeleteFunc(out, func(name string) bool { _, own := local[name]; return own })
		}
	}
	return out
}

// matched is out and the names v holds under a matches key at any depth.
func matched(v canon.Value, out []string) []string {
	switch x := v.(type) {
	case canon.Array:
		for _, m := range x {
			out = matched(m, out)
		}
	case canon.Object:
		for k, m := range x {
			if k == "matches" {
				out = append(out, ruleNames(m)...)
			}
			out = matched(m, out)
		}
	}
	return out
}

// ruleNames is the rules a matches names: one, or each that is given
// arguments.
func ruleNames(v canon.Value) []string {
	switch x := v.(type) {
	case canon.String:
		return []string{string(x)}
	case canon.Object:
		return slices.Collect(maps.Keys(x))
	}
	return nil
}
