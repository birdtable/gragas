package coreapi

// The rules that wait, in a project's build (spec S39): an entry of one is
// built as the lock has it in force, and what waits goes to a second file.

import (
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// heldBack is packages with each entry of a rule that waits as waits has it in
// force, and the values a second file is built with. A rule that did not bind
// the key is taken out of the entry, and a value in force stays only where each
// rule left in it waits; aside are the rules that count for nothing there, as
// one left out of the whole project has no row. The project's own rules, own,
// have no row either and are not counted. onTrial are the rules on trial: an
// entry is a trial where every rule left at it is one, and only then does a
// trial own rule set anything over what is held. It changes no rule that was not in
// force: its level does that (project.WaitingLevels).
func heldBack(waits []model.LockWait, own map[model.RuleID][]model.Binding, aside, onTrial map[model.RuleID]bool, tool string, packages []plugin.BuildPackage) (out []plugin.BuildPackage, shown []plugin.RuleChange, err error) {
	seconds := secondValues{rows: map[[3]string]int{}, shown: []plugin.RuleChange{}}
	if len(waits) == 0 {
		return packages, seconds.shown, nil
	}
	out = slices.Clone(packages)
	by := buildHolds{waits: waits, own: own, aside: aside, onTrial: onTrial}
	for i, pkg := range out {
		entries := make([]plugin.BuildEntry, 0, len(pkg.Entries))
		for _, e := range pkg.Entries {
			held, row, kept, err := heldEntry(by, tool, pkg.Folder, e)
			if err != nil {
				return nil, nil, err
			}
			if !kept {
				continue
			}
			entries = append(entries, held)
			if row != nil {
				if err := seconds.add(tool, *row, e.Target, pkg.Folder); err != nil {
					return nil, nil, err
				}
			}
		}
		out[i].Entries = entries
	}
	return out, seconds.everywhere(), nil
}

// buildHolds is what heldBack holds each entry by.
type buildHolds struct {
	waits          []model.LockWait
	own            map[model.RuleID][]model.Binding
	aside, onTrial map[model.RuleID]bool
}

// heldEntry is e of folder as heldBack builds it, the row it is held by, nil
// for none, and whether it is built at all.
func heldEntry(by buildHolds, tool, folder string, e plugin.BuildEntry) (plugin.BuildEntry, *model.LockWait, bool, error) {
	found, rules, all := waitRows(by.waits, by.own, by.aside, tool, folder, e)
	if len(rules) == 0 && len(e.Rules) > 0 {
		return e, nil, false, nil
	}
	dropped := len(rules) < len(e.Rules)
	e.Rules = rules
	e.Trial = len(rules) > 0 && !slices.ContainsFunc(rules, func(r string) bool { return !by.onTrial[model.RuleID(r)] })
	mine := ownAt(by.own, by.onTrial, tool, e)
	// with the release's rules out, what they set at the key is out too
	if dropped && !slices.ContainsFunc(rules, func(r string) bool { _, ok := by.own[model.RuleID(r)]; return !ok }) {
		alone, err := ownAlone(e, mine)
		if err != nil {
			return e, nil, false, fmt.Errorf("%s: %s as your own rules set it is not one a plugin can be given: %w", tool, e.Key, err)
		}
		return alone, nil, true, nil
	}
	at := slices.IndexFunc(found, func(w model.LockWait) bool { return w.Held != nil })
	if !all || at < 0 {
		return e, nil, true, nil
	}
	held, err := atHeld(tool, e, *found[at].Held, found[at].Waiting, mine)
	return held, &found[at], true, err
}

// waitRows are the rows of e's rules in folder, the rules left in e once those
// that did not bind its key are out, and whether each rule left waits there but
// for the own rules and those aside.
func waitRows(waits []model.LockWait, own map[model.RuleID][]model.Binding, aside map[model.RuleID]bool, tool, folder string,
	e plugin.BuildEntry,
) (found []model.LockWait, rules []string, all bool) {
	all = true
	for _, rule := range e.Rules {
		_, mine := own[model.RuleID(rule)]
		w, ok := project.ValueInForce(waits, model.RuleID(rule), tool, model.TargetType(e.Target), e.Key, folder)
		switch {
		case ok && w.Held != nil && w.Held.Severity == model.SeverityOff:
			continue
		case ok:
			found = append(found, w)
		case !aside[model.RuleID(rule)] && !mine:
			all = false
		}
		rules = append(rules, rule)
	}
	return found, rules, all
}

// ownBound are the project's own rules, own, each with the bindings behind
// entries that are its.
func ownBound(own map[model.RuleID]bool, entries []link.Entry) map[model.RuleID][]model.Binding {
	out := map[model.RuleID][]model.Binding{}
	for id := range own {
		out[id] = nil
	}
	for _, e := range entries {
		for _, b := range e.Bound {
			if own[b.Rule] {
				out[b.Rule] = append(out[b.Rule], b.Binding)
			}
		}
	}
	return out
}

// leftOutWhole are the rules of leftOut that are left out of every folder.
func leftOutWhole(leftOut []plugin.RuleLeftOut) map[model.RuleID]bool {
	out := map[model.RuleID]bool{}
	for _, l := range leftOut {
		if len(l.Folders) == 0 {
			out[model.RuleID(l.Rule)] = true
		}
	}
	return out
}

// secondValues are the values a second file is built with, one row for a rule,
// key and target, with the folders that hold it.
type secondValues struct {
	rows  map[[3]string]int
	shown []plugin.RuleChange
}

// add puts what waits by w, held in folder, among the rows, where a second
// file can carry it.
func (s *secondValues) add(tool string, w model.LockWait, target plugin.Target, folder string) error {
	value, carried := project.ShownValue(w)
	if !carried {
		return nil
	}
	key := [3]string{string(w.Rule), w.Key, string(w.Target)}
	at, seen := s.rows[key]
	if !seen {
		v, err := link.Canon(value)
		if err != nil {
			return fmt.Errorf("%s: the value of %s that waits is not one a plugin can be given: %w", tool, w.Key, err)
		}
		at, s.rows[key] = len(s.shown), len(s.shown)
		s.shown = append(s.shown, plugin.RuleChange{Rule: string(w.Rule), Key: w.Key, Target: target, Value: v, Folders: []string{}})
	}
	s.shown[at].Folders = append(s.shown[at].Folders, folder)
	return nil
}

// everywhere is the rows, with no folder for one the project's root holds.
func (s *secondValues) everywhere() []plugin.RuleChange {
	for i := range s.shown {
		if slices.Contains(s.shown[i].Folders, "") {
			s.shown[i].Folders = []string{}
		}
	}
	return s.shown
}

// atHeld is e with each part that the release has changed as held has it. A
// part that is as it was stays as the build narrowed it. What mine, the own
// rules' bindings at e, set stays over what is held: it waits for nothing, also
// where the release moves to the same.
func atHeld(tool string, e plugin.BuildEntry, held, next model.LockSetting, mine []model.Binding) (plugin.BuildEntry, error) {
	var err error
	if held.Severity != next.Severity {
		s := plugin.Severity(loudest(held.Severity, mine))
		e.Severity, e.Off = &s, nil
	}
	if !project.SameValue(held.Value, next.Value) {
		value := held.Value
		if v := ownValue(mine); v != nil {
			value = v
		}
		if e.Value, err = canonOrNone(value); err != nil {
			return e, fmt.Errorf("%s: the value of %s in force is not one a plugin can be given: %w", tool, e.Key, err)
		}
	}
	if !project.SameValue(held.Options, next.Options) {
		options := held.Options
		if len(mine) > 0 {
			options = ownOptions(held.Options, mine)
		}
		if e.Options, err = canonOrNone(optionsOrNone(options)); err != nil {
			return e, fmt.Errorf("%s: the options of %s in force are not ones a plugin can be given: %w", tool, e.Key, err)
		}
	}
	return e, nil
}

// ownAlone is e as mine, the own rules' bindings at it, set it with no other.
func ownAlone(e plugin.BuildEntry, mine []model.Binding) (plugin.BuildEntry, error) {
	s := plugin.Severity(loudest(model.SeverityOff, mine))
	e.Severity, e.Off = &s, nil
	var err error
	if e.Value, err = canonOrNone(ownValue(mine)); err != nil {
		return e, err
	}
	e.Options, err = canonOrNone(optionsOrNone(ownOptions(nil, mine)))
	return e, err
}

// ownAt are the bindings of the own rules of e at its key of tool that set it:
// those of the active ones, and of the trial ones where e is a trial.
func ownAt(own map[model.RuleID][]model.Binding, onTrial map[model.RuleID]bool, tool string, e plugin.BuildEntry) []model.Binding {
	var out []model.Binding
	for _, rule := range e.Rules {
		if onTrial[model.RuleID(rule)] && !e.Trial {
			continue
		}
		for _, b := range own[model.RuleID(rule)] {
			if b.Tool == tool && b.Key == e.Key && string(b.Target) == string(e.Target) {
				out = append(out, b)
			}
		}
	}
	return out
}

// loudest is the loudest of held and the severities of mine.
func loudest(held model.Severity, mine []model.Binding) model.Severity {
	order := []model.Severity{model.SeverityOff, model.SeverityInfo, model.SeverityWarning, model.SeverityError}
	for _, b := range mine {
		if slices.Index(order, b.Severity) > slices.Index(order, held) {
			held = b.Severity
		}
	}
	return held
}

// ownValue is the value mine, the own rules' bindings of one entry, set, nil
// for none. Bindings that joined hold equal values.
func ownValue(mine []model.Binding) any {
	for _, b := range mine {
		if b.Value != nil {
			return b.Value
		}
	}
	return nil
}

// ownOptions is the options of an entry as mine, the own rules' bindings at it,
// set them over held, joined as the linker joins (link.JoinOptions): the keys
// are the own rules', an option stands whole, and only the object of one its
// binding's MembersAdd names gets the held members beside the own ones, an own
// member first, and an object empty on either side the own one whole.
func ownOptions(held map[string]any, mine []model.Binding) map[string]any {
	out := map[string]any{}
	for _, b := range mine {
		for k, v := range b.Options {
			before, ok := out[k]
			if !ok {
				before = held[k]
			}
			from, fromObject := ordered.Plain(before).(map[string]any)
			own, ownObject := ordered.Plain(v).(map[string]any)
			// an empty object may ban everything, so it joins no filled one
			if !slices.Contains(b.MembersAdd, k) || !fromObject || !ownObject || len(from) == 0 || len(own) == 0 {
				out[k] = v
				continue
			}
			joined := maps.Clone(from)
			maps.Copy(joined, own)
			out[k] = joined
		}
	}
	return out
}

// optionsOrNone is options, nil where it holds no key.
func optionsOrNone(options map[string]any) any {
	if len(options) == 0 {
		return nil
	}
	return options
}

// canonOrNone is v as a plugin is given it, nil for none.
func canonOrNone(v any) (canon.Value, error) {
	if v == nil {
		return nil, nil
	}
	c, err := link.Canon(v)
	if err != nil {
		return nil, fmt.Errorf("canon: %w", err)
	}
	return c, nil
}

// filledOf are the bindings behind e as book writes them, where the project's
// places fill one of them; else none.
func filledOf(book model.Book, e link.Entry) []model.LockFill {
	var out []model.LockFill
	filled := false
	for _, id := range e.Rules {
		for _, r := range book.Rules {
			if r.ID != id {
				continue
			}
			for _, b := range r.Bindings {
				if b.Tool == e.Binding.Tool && b.Target == e.Binding.Target && b.Key == e.Binding.Key {
					out = append(out, model.LockFill{Rule: id, Options: b.Options, Fills: b.Fills})
					filled = filled || b.Fills != nil
				}
			}
		}
	}
	if !filled {
		return nil
	}
	return out
}

// refilled are waits with the options of each place-filled setting made anew
// from the places of pinned. A value in force that no place fills any more is
// held at off, as its entry would not be built. Pins and places that do not fit
// book leave the rows as they are; the build says why.
func refilled(waits []model.LockWait, book model.Book, pinned map[string]any) []model.LockWait {
	out := slices.Clone(waits)
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return out
	}
	anew := func(w model.LockWait, s model.LockSetting) model.LockSetting {
		if len(s.Filled) == 0 {
			return s
		}
		e := link.Entry{}
		for _, b := range s.Filled {
			e.Bound = append(e.Bound, link.Bound{Rule: b.Rule, Binding: model.Binding{Tool: w.Tool, Target: w.Target, Key: w.Key,
				Severity: s.Severity, Value: s.Value, Options: b.Options, Fills: b.Fills}})
		}
		left, _, err := link.Released([]link.Entry{e}, f.places, false, f.onTrial)
		switch {
		case err != nil:
		case len(left) == 0:
			s.Severity, s.Options = model.SeverityOff, nil
		default:
			s.Options = left[0].Binding.Options
		}
		return s
	}
	for i, w := range out {
		out[i].Waiting = anew(w, w.Waiting)
		if w.Held != nil {
			held := anew(w, *w.Held)
			out[i].Held = &held
		}
	}
	return out
}
