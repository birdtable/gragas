package coreapi

// How a plan says a rule is held, before a change and after it.

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// rulesAlone is a book of rules, for the release diff.
func rulesAlone(rules []model.Rule) model.Bundle { return model.Bundle{Book: model.Book{Rules: rules}} }

// bothSides calls each with every rule of now that was has too, by its id or the
// one diff says it had, and what differs of it.
func bothSides(diff []release.RuleDiff, was, now []model.Rule, each func(old, r model.Rule, d release.RuleDiff)) {
	olds, diffs := map[model.RuleID]model.Rule{}, map[model.RuleID]release.RuleDiff{}
	for _, r := range was {
		olds[r.ID] = r
	}
	for _, d := range diff {
		diffs[d.ID] = d
	}
	for _, r := range now {
		d, id := diffs[r.ID], r.ID
		if d.Was != "" {
			id = d.Was
		}
		if old, ok := olds[id]; ok {
			each(old, r, d)
		}
	}
}

// scopesBetween are the rules that diff, the diff of was and now, gives another
// scope or other exemptions.
func scopesBetween(diff []release.RuleDiff, was, now []model.Rule) []project.PlanScope {
	var out []project.PlanScope
	bothSides(diff, was, now, func(old, r model.Rule, d release.RuleDiff) {
		if slices.Contains(d.Changes, release.RuleScope) {
			out = append(out, project.PlanScope{Rule: r.ID, Before: whereApplies(old), After: whereApplies(r)})
		}
	})
	return out
}

// whereApplies is the scope of r and its exemptions in words.
func whereApplies(r model.Rule) string {
	words := func(parts, paths, kinds, tags []string) string {
		var out []string
		for _, l := range []struct {
			name string
			of   []string
		}{{"parts ", parts}, {"paths ", paths}, {"kinds ", kinds}, {"tags ", tags}} {
			if len(l.of) > 0 {
				out = append(out, l.name+strings.Join(l.of, " or "))
			}
		}
		return strings.Join(out, " and ")
	}
	out := "everywhere"
	if s := r.Scope; s != nil {
		if of := words(s.Parts, s.Paths, s.Kinds, s.Tags); of != "" {
			out = of
		}
	}
	for _, e := range r.Exemptions {
		out += ", except " + words(nil, e.Paths, e.Kinds, e.Tags)
	}
	return out
}

// settingsBetween are the settings that differ in diff, the diff of was and now,
// and those of which only what fills them or what they miss differs, which the
// diff does not hold. A remedy is no setting. Which way is stricter is not ranked.
func settingsBetween(diff []release.RuleDiff, was, now []model.Rule) []project.PlanSetting {
	var out []project.PlanSetting
	bothSides(diff, was, now, func(old, r model.Rule, d release.RuleDiff) {
		said := map[release.BoundEntry]bool{}
		add := func(from, to release.BoundEntry) {
			said[to] = true
			before, after := entryBothWays(bindingsAt(old, from), bindingsAt(r, to))
			out = append(out, project.PlanSetting{Rule: r.ID, Tool: to.Tool, Key: to.Key, Before: before, After: after})
		}
		for _, b := range d.Bindings {
			switch {
			case b.Change == release.BindingRemedy:
			case b.Was != nil:
				add(*b.Was, b.Entry)
			default:
				add(b.Entry, b.Entry)
			}
		}
		for _, b := range r.Bindings {
			e := release.BoundEntry{Tool: b.Tool, Target: b.Target, Key: b.Key}
			if !said[e] && !slices.EqualFunc(bindingsAt(old, e), bindingsAt(r, e), sameBeyondDiff) {
				add(e, e)
			}
		}
	})
	return out
}

// sameBeyondDiff is whether a and b are the same in what the release diff does not
// compare: what fills them, and the part they miss, which makes a rule half held.
func sameBeyondDiff(a, b model.Binding) bool {
	return a.Misses == b.Misses && inJSON(a.Fills) == inJSON(b.Fills)
}

// bindingsAt are the bindings of r at the entry e, more than one where a rule binds
// it so.
func bindingsAt(r model.Rule, e release.BoundEntry) []model.Binding {
	var out []model.Binding
	for _, b := range r.Bindings {
		if b.Tool == e.Tool && b.Target == e.Target && b.Key == e.Key {
			out = append(out, b)
		}
	}
	return out
}

// notSet stands for an entry a rule does not bind.
const notSet = "not set"

// entryBothWays are the words of one entry before and after, which are never the same:
// value, options and severity, and what else differs of the binding.
func entryBothWays(was, now []model.Binding) (before, after string) {
	for i := range min(len(was), len(now)) {
		if before, after = entryWords(was[i], now[i]); before != after {
			return before, after
		}
	}
	switch {
	case len(was) == 0 && len(now) > 0:
		return notSet, valueWords(now[0])
	case len(now) == 0 && len(was) > 0:
		return valueWords(was[0]), notSet
	}
	return before, after + ", held in another way"
}

// entryWords are the words of a binding before and after.
func entryWords(was, now model.Binding) (before, after string) {
	var old, is []string
	for _, m := range []struct{ name, was, now string }{
		{"key", was.Key, now.Key},
		{"rung", numberOrNone(int(was.Rung)), numberOrNone(int(now.Rung))},
		{"run point", string(was.RunPoint), string(now.RunPoint)},
		{"pair", numberOrNone(was.Pair), numberOrNone(now.Pair)},
		{"pair path", was.PairPath, now.PairPath},
		{"checker", was.Checker, now.Checker},
		{"tightened rule", string(was.Tightens), string(now.Tightens)},
		{"owner", ownerWords(was.Owner), ownerWords(now.Owner)},
		{"fills", jsonOrNone(was.Fills), jsonOrNone(now.Fills)},
	} {
		if m.was != m.now {
			old, is = append(old, memberWords(m.name, m.was)), append(is, memberWords(m.name, m.now))
		}
	}
	if was.Misses != now.Misses {
		had, has := missesWords(was.Misses, now.Misses)
		old, is = append(old, had), append(is, has)
	}
	before, after = valueWords(was), valueWords(now)
	if len(old) > 0 {
		before, after = before+" ("+strings.Join(old, ", ")+")", after+" ("+strings.Join(is, ", ")+")"
	}
	return before, after
}

// missesWords say that a binding misses a part of its rule, before and after, and
// not which: that is prose.
func missesWords(was, now string) (before, after string) {
	const none, part = "no misses", "misses part of the rule"
	switch {
	case was == "":
		return none, part
	case now == "":
		return part, none
	}
	return part, "misses another part"
}

func memberWords(name, v string) string {
	if v == "" {
		return "no " + name
	}
	return name + " " + v
}

func numberOrNone(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func jsonOrNone(v any) string {
	if v == nil {
		return ""
	}
	return inJSON(v)
}

func ownerWords(o *model.BindingOwner) string {
	if o == nil {
		return ""
	}
	return inJSON(o.Filled())
}

// valueWords are the value, the options and the severity of b, each where there
// is one.
func valueWords(b model.Binding) string {
	var words []string
	if b.Value != nil {
		words = append(words, inJSON(b.Value))
	}
	if len(b.Options) > 0 {
		words = append(words, inJSON(b.Options))
	}
	return strings.Join(append(words, string(b.Severity)), " ")
}

// inJSON is v as JSON has it.
func inJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "a value that can't be shown"
	}
	return string(data)
}
