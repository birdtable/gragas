package project

// The rules that wait (spec S39, S40): what an upgrade found new, stricter or
// looser stays as it was, by the rows of the lock, until a person raises it.

import (
	"bytes"
	"encoding/json/v2"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// SameValue says whether a and b, each a value or the options of an entry,
// are written the same.
func SameValue(a, b any) bool {
	x, errA := json.Marshal(a, json.Deterministic(true))
	y, errB := json.Marshal(b, json.Deterministic(true))
	return errA == nil && errB == nil && bytes.Equal(x, y)
}

// ValueInForce is the row that says what is in force at the entry of tool, target
// and key for rule in folder, a path from the project's root, and whether the
// rule waits there. A wait holds in every folder, so folder says nothing here.
func ValueInForce(waits []model.LockWait, rule model.RuleID, tool string, target model.TargetType, key, _ string) (model.LockWait, bool) {
	for _, w := range waits {
		if w.Rule == rule && w.Tool == tool && w.Target == target && w.Key == key {
			return w, true
		}
	}
	return model.LockWait{}, false
}

// ShownValue is the value of w that a second file can be built with: the
// release's value, or its options, where that is all the plugin takes in the
// place of what is in force. A looser one finds nothing more, so it is in no
// second file.
func ShownValue(w model.LockWait) (any, bool) {
	if w.Looser || w.Held == nil || w.Held.Severity == model.SeverityOff {
		return nil, false
	}
	held, next := *w.Held, w.Waiting
	switch {
	case held.Value != nil && held.Options != nil || next.Value != nil && next.Options != nil:
		return nil, false
	case next.Value != nil && !SameValue(held.Value, next.Value):
		return next.Value, true
	case held.Value == nil && next.Value == nil && held.Options != nil && next.Options != nil && !SameValue(held.Options, next.Options):
		return next.Options, true
	}
	return nil, false
}

// WaitingLevels is levels with a line for each rule of waits that was not in
// force: at report, or as the lines for new say, until a line of the pin names
// the rule itself for the whole project.
func WaitingLevels(levels []model.PinLevel, waits []model.LockWait, day string) []model.PinLevel {
	inForce := map[model.RuleID]bool{}
	for _, w := range waits {
		inForce[w.Rule] = inForce[w.Rule] || w.Held != nil
	}
	var ids []model.RuleID
	for _, w := range waits {
		if !inForce[w.Rule] && !slices.Contains(ids, w.Rule) {
			ids = append(ids, w.Rule)
		}
	}
	out := slices.Clone(levels)
	for _, id := range ids {
		name := model.LevelForRule + string(id)
		if slices.ContainsFunc(levels, func(k model.PinLevel) bool { return k.For == name && k.In == nil && !levelEnded(k, day) }) {
			continue
		}
		out = append(out, model.PinLevel{For: name, Is: model.LoudReport, Waiting: true})
		for _, k := range levels {
			if k.For == model.LevelForNew {
				k.For = name
				out = append(out, k)
			}
		}
	}
	return out
}

// WaitEntry names one entry of one rule.
type WaitEntry struct {
	Rule   model.RuleID
	Tool   string
	Target model.TargetType
	Key    string
}

// NextWaits are the rows of the lock after a move from the entries of was to
// those of now on day. A rule was holds nothing of waits, as does a key a rule
// did not bind (as new where the rule itself still waits as new); an entry that differs stays as was has it; and a row that
// stands keeps what it holds in force and its day. A row ends where the release
// is back at what is in force, or holds the entry no more. looser says that
// next reports less than held.
func NextWaits(standing []model.LockWait, was, now map[WaitEntry]model.LockSetting,
	order func(e WaitEntry, held, next model.LockSetting) (looser, changed bool), day string,
) []model.LockWait {
	rows := map[WaitEntry]model.LockWait{}
	inForce := map[model.RuleID]bool{}
	for _, w := range standing {
		inForce[w.Rule] = inForce[w.Rule] || w.Held != nil
		rows[WaitEntry{w.Rule, w.Tool, w.Target, w.Key}] = w
	}
	bound := map[model.RuleID]bool{}
	for e := range was {
		bound[e.Rule] = true
	}
	var out []model.LockWait
	for e, next := range now {
		w, stands := rows[e]
		if !stands {
			w = model.LockWait{Rule: e.Rule, Tool: e.Tool, Target: e.Target, Key: e.Key, Since: day}
			held, had := was[e]
			switch {
			case had:
				w.Held = &held
			case bound[e.Rule] && !AsNew(inForce, e.Rule):
				w.Held = &model.LockSetting{Severity: model.SeverityOff}
			}
		}
		w.Waiting, w.Looser, w.Changed = next, false, false
		if w.Held != nil {
			if SameSetting(*w.Held, next) {
				continue
			}
			if w.Held.Severity != model.SeverityOff {
				w.Looser, w.Changed = order(e, *w.Held, next)
			}
		}
		out = append(out, w)
	}
	slices.SortFunc(out, compareWaits)
	return out
}

// AsNew is whether id has rows and none of them holds anything in force.
// inForce says of each rule with a row whether one of its rows holds something.
func AsNew(inForce map[model.RuleID]bool, id model.RuleID) bool {
	held, stands := inForce[id]
	return stands && !held
}

// SameSetting is whether a and b are one severity, value and options.
func SameSetting(a, b model.LockSetting) bool {
	return a.Severity == b.Severity && SameValue(a.Value, b.Value) && SameValue(a.Options, b.Options)
}

// WaitLine says one row of the rules that wait, with what is in force and what
// waits.
func WaitLine(w model.LockWait) string {
	at := string(w.Rule) + " (" + w.Tool + " " + w.Key + ")"
	switch {
	case w.Held == nil:
		return "new: " + at + " waits; the release holds it at " + settingText(w.Waiting)
	case w.Held.Severity == model.SeverityOff:
		return "new: " + at + " is not built; " + settingText(w.Waiting) + " waits; no second file carries it"
	}
	word := "stricter: "
	switch {
	case w.Looser:
		word = "looser: "
	case w.Changed:
		word = "changed: "
	}
	line := word + at + " stays at " + settingText(*w.Held) + "; " + settingText(w.Waiting) + " waits"
	if _, carried := ShownValue(w); !carried && !w.Looser {
		line += "; no second file carries it"
	}
	return line
}

// settingText is a setting in words: its severity, then its value and its
// options as JSON.
func settingText(s model.LockSetting) string {
	out := string(s.Severity)
	if s.Value != nil {
		out += " " + jsonText(s.Value)
	}
	if len(s.Options) > 0 {
		out += " with " + jsonText(s.Options)
	}
	return out
}

// RaisedLine says one row as gragas raise takes it: what was in force, and
// what is from now.
func RaisedLine(w model.LockWait) string {
	at := string(w.Rule) + " (" + w.Tool + " " + w.Key + "): "
	if w.Held == nil {
		return at + "raised to " + settingText(w.Waiting)
	}
	line := at + "from " + settingText(*w.Held) + " to " + settingText(w.Waiting)
	switch {
	case w.Looser:
		line += ", which is looser"
	case w.Changed:
		line += ", which is changed"
	}
	return line
}
