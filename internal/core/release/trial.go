package release

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// lostWarning is delta with each entry, of a rule on trial in now, whose tool
// lost its warning level since the last release: the entry now fails as an
// error, so it counts as a tightened binding (S53). An entry added in this
// release is said as added, and a new rule as new.
func lostWarning(delta Delta, now []model.Rule, lost func(tool string) bool) Delta {
	if lost == nil {
		return delta
	}
	for _, r := range now {
		if r.Status != model.Trial {
			continue
		}
		var entries []BoundEntry
		for _, b := range r.Bindings {
			if e := entryOf(b); lost(b.Tool) && !slices.Contains(entries, e) {
				entries = append(entries, e)
			}
		}
		if len(entries) > 0 {
			delta.Rules = tightenedIn(delta.Rules, r, entries)
		}
	}
	return delta
}

// tightenedIn is rules with each of entries, of the rule r, marked as one that
// lost its warning level.
func tightenedIn(rules []RuleDiff, r model.Rule, entries []BoundEntry) []RuleDiff {
	at, found := slices.BinarySearchFunc(rules, r.ID, func(d RuleDiff, id model.RuleID) int {
		return byID(model.Rule{ID: d.ID}, model.Rule{ID: id})
	})
	if !found {
		rules = slices.Insert(rules, at, RuleDiff{ID: r.ID, WasStrength: r.Strength, Strength: r.Strength, WasStatus: r.Status, Status: r.Status})
	}
	d := &rules[at]
	if slices.Contains(d.Changes, RuleAdded) {
		return rules
	}
	for _, e := range entries {
		i := slices.IndexFunc(d.Bindings, func(b BindingDiff) bool {
			return b.Entry == e && (b.Change == BindingAdded || b.Change == BindingTightened)
		})
		switch {
		case i < 0:
			d.Bindings = append(d.Bindings, BindingDiff{Entry: e, Change: BindingTightened, LostWarning: true})
		case d.Bindings[i].Change == BindingTightened:
			d.Bindings[i].LostWarning = true
		}
	}
	slices.SortStableFunc(d.Bindings, func(a, b BindingDiff) int { return compareEntry(a.Entry, b.Entry) })
	return rules
}
