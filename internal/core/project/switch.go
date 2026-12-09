package project

// gragas switch's plan (S28, S43, S71): what moving a project from the
// rulebook it pins to another one does, rule by rule, and to the project's
// waivers, baselines and copied presets. The plan reads a rule map in the
// direction of the switch: the map the rulebook left publishes toward the
// one arrived at first, then the one the rulebook arrived at publishes
// toward the one left, read in reverse; either is used whole, never merged,
// and the plan names it and the side that published it. With neither, each
// rule is matched by its presets' bindings (a preset diff), and every match
// is marked a guess, never shown as a mapping. This build plans a switch and
// writes nothing.

import (
	"github.com/birdtable/gragas/internal/model"
)

// The sections of a switch's plan, in the order a person reads them. A
// section with nothing in it is left out.
const (
	SwitchMap     = "The rule map"
	SwitchRules   = "Rule by rule"
	SwitchWritten = "What is written where"
	SwitchRekeyed = "Re-keyed or orphaned"
	SwitchCopies  = "Copied presets"
)

// PresetDiff is what a switch with no rule map matches rules by, as the
// lock's provenance names it.
const PresetDiff = "preset diff"

// SwitchSide is one release of a switch: the rulebook and version, its
// rules in the release's order, and the rule maps it publishes.
type SwitchSide struct {
	Rulebook, Version string
	Rules             []model.Rule
	Maps              []model.BundleRuleMap
}

func (s SwitchSide) name() string { return s.Rulebook + " " + s.Version }

// SwitchInput is what a switch's plan is made of: the release left From and
// the release arrived at To; Guess, the preset diff a switch with no rule
// map matches a rule of From against To's rules by (nil matches none); and
// the project's waivers, baselines and copied presets.
type SwitchInput struct {
	From, To  SwitchSide
	Guess     func(left model.Rule, arrived []model.Rule) (model.RuleID, model.MapMark, bool)
	Waivers   []model.Waiver
	Baselines []model.Baseline
	Copied    []model.Digested
}

// switchRow is what one rule of From becomes in To: the rule arrived at and
// the mark, MapNone when nothing arrives; guess says a preset diff matched
// it, so it is not a mapping. A guess whose bindings cannot be compared has
// no mark.
type switchRow struct {
	arrived model.RuleID
	mark    model.MapMark
	guess   bool
}

// PlanSwitch is the plan of in: the pin and the lock moving from From to To,
// the map it read and who published it, what each rule of From becomes and
// each rule of To that nothing arrives at, the waivers re-keyed or orphaned,
// the baselines re-keyed or dropped, and the copied presets written again.
// It writes nothing, so what is written where says so.
func PlanSwitch(in SwitchInput) (model.Delta, []model.Section) {
	delta := model.Delta{Changes: []model.Change{
		{Entity: "pin", Field: "rulebook", Before: in.From.Rulebook, After: in.To.Rulebook},
		{Entity: "pin", Field: "version", Before: in.From.Version, After: in.To.Version},
		{Entity: "lock", Field: "release", Before: in.From.name(), After: in.To.name()},
	}}
	rows, source := switchRows(in)
	out := []model.Section{
		{Title: SwitchMap, Lines: []string{source}},
		{Title: SwitchRules, Lines: switchRuleLines(in, rows)},
		{Title: SwitchWritten, Lines: []string{"nothing: this build plans a switch and does not apply it yet"}},
	}
	if lines := switchRekeyed(in, rows); len(lines) > 0 {
		out = append(out, model.Section{Title: SwitchRekeyed, Lines: lines})
	}
	if lines := switchCopies(in); len(lines) > 0 {
		out = append(out, model.Section{Title: SwitchCopies, Lines: lines})
	}
	return delta, out
}

// switchRows is what each rule of From becomes, by its id, and the line that
// names where that was read: the map From publishes toward To's rulebook,
// else the map To publishes toward From's read in reverse, else a preset
// diff. A rule of From no row of the map names is gone, as the map says
// nothing arrives at it.
func switchRows(in SwitchInput) (map[model.RuleID]switchRow, string) {
	rows := map[model.RuleID]switchRow{}
	if m, ok := switchMapToward(in.From.Maps, in.To.Rulebook); ok {
		for _, r := range m.Rows {
			if _, seen := rows[r.Left]; !seen {
				rows[r.Left] = switchRow{arrived: r.Arrived, mark: r.Mark}
			}
		}
		return rows, "the rule map " + in.From.Rulebook + " publishes toward " + in.To.Rulebook + ", in release " + in.From.Version + ", used whole"
	}
	if m, ok := switchMapToward(in.To.Maps, in.From.Rulebook); ok {
		for _, r := range m.Rows {
			if _, seen := rows[r.Arrived]; r.Arrived != "" && !seen {
				rows[r.Arrived] = switchRow{arrived: r.Left, mark: switchReversed(r.Mark)}
			}
		}
		return rows, "the rule map " + in.To.Rulebook + " publishes toward " + in.From.Rulebook + ", in release " + in.To.Version +
			", read in reverse and used whole: a rule it marks tighter is weaker in this direction, and one it marks weaker tighter"
	}
	for _, r := range in.From.Rules {
		if in.Guess == nil {
			break
		}
		if id, mark, ok := in.Guess(r, in.To.Rules); ok {
			rows[r.ID] = switchRow{arrived: id, mark: mark, guess: true}
		}
	}
	return rows, "no rule map: neither release publishes one between " + in.From.Rulebook + " and " + in.To.Rulebook +
		", so each rule is matched by its presets' bindings (a " + PresetDiff + "), and every match is a guess"
}

// switchMapToward is the first map of maps toward the rulebook named.
func switchMapToward(maps []model.BundleRuleMap, rulebook string) (model.BundleRuleMap, bool) {
	for _, m := range maps {
		if m.Toward == rulebook {
			return m, true
		}
	}
	return model.BundleRuleMap{}, false
}

// switchReversed is a mark read the other way: what asks more one way asks
// less the other.
func switchReversed(m model.MapMark) model.MapMark {
	switch m {
	case model.MapTighter:
		return model.MapWeaker
	case model.MapWeaker:
		return model.MapTighter
	case model.MapSame, model.MapNone:
		return m
	}
	return m
}

// switchRowOf is what the rule of From with id becomes: gone when no row
// names it or the row names nothing arrived at.
func switchRowOf(rows map[model.RuleID]switchRow, id model.RuleID) switchRow {
	r, ok := rows[id]
	if !ok || r.arrived == "" {
		return switchRow{mark: model.MapNone, guess: r.guess}
	}
	return r
}

// switchRuleLines is a line for each rule of From, in From's order, then one
// for each rule of To that nothing arrives at, in To's order.
func switchRuleLines(in SwitchInput, rows map[model.RuleID]switchRow) []string {
	var out []string
	reached := map[model.RuleID]bool{}
	for _, r := range in.From.Rules {
		row := switchRowOf(rows, r.ID)
		reached[row.arrived] = true
		out = append(out, switchRuleLine(in, r.ID, row))
	}
	for _, r := range in.To.Rules {
		if !reached[r.ID] {
			out = append(out, "new: "+string(r.ID)+", which nothing in "+in.From.name()+" arrives at")
		}
	}
	return out
}

// switchRuleLine says what the rule left becomes, a guess marked as one.
func switchRuleLine(in SwitchInput, left model.RuleID, row switchRow) string {
	l, a := string(left), string(row.arrived)
	var line string
	switch row.mark {
	case model.MapNone:
		return "gone: " + l + ", which nothing in " + in.To.name() + " arrives at"
	case model.MapSame:
		line = "kept: " + l + " is " + a
	case model.MapTighter:
		line = "tighter: " + l + " becomes " + a + ", which asks more"
	case model.MapWeaker:
		line = "weaker: " + l + " becomes " + a + ", which asks less"
	default:
		line = "not compared: " + l + " becomes " + a + ", and their bindings cannot be compared"
	}
	if row.guess {
		line = "a guess, " + line + ": no rule map says so, only their presets' bindings"
	}
	return line
}

// switchRuleOf finds a rule of From by its id or an alias it keeps, as a
// waiver or a baseline may name it; "" when From holds neither.
func switchRuleOf(rules []model.Rule, name string) model.RuleID {
	for _, r := range rules {
		if string(r.ID) == name {
			return r.ID
		}
	}
	for _, r := range rules {
		for _, a := range r.Aliases {
			if string(a) == name {
				return r.ID
			}
		}
	}
	return ""
}

// switchRekeyed are the open waivers the switch re-keys or orphans, then the
// baselines it re-keys or drops, each in the project's order. A waiver or a
// baseline whose rule is the same id in To is not listed. One whose rule
// From does not hold is orphaned or dropped too: nothing in To arrives at it.
func switchRekeyed(in SwitchInput, rows map[model.RuleID]switchRow) []string {
	var out []string
	for _, w := range in.Waivers {
		if w.State == model.WaiverClosed {
			continue
		}
		if line, ok := switchMoves(in, rows, w.Rule, "orphaned"); ok {
			out = append(out, "waiver "+w.ID+" of "+w.Rule+" for "+w.Path+": "+line)
		}
	}
	for _, b := range in.Baselines {
		if line, ok := switchMoves(in, rows, b.Rule, "dropped"); ok {
			out = append(out, "baseline "+b.ID+" of "+b.Rule+" ("+b.Tool+"): "+line)
		}
	}
	return out
}

// switchMoves is what the switch does to a record naming the rule name:
// re-keyed to the rule arrived at, a guess marked as one, or lost (orphaned
// or dropped) when nothing arrives; ok is false when the rule keeps its id.
func switchMoves(in SwitchInput, rows map[model.RuleID]switchRow, name, lost string) (string, bool) {
	id := switchRuleOf(in.From.Rules, name)
	if id == "" {
		return lost + ": " + in.From.name() + " holds no rule " + name + ", so nothing in " + in.To.name() + " arrives at it", true
	}
	row := switchRowOf(rows, id)
	switch {
	case row.mark == model.MapNone:
		return lost + ": nothing in " + in.To.name() + " arrives at " + string(id), true
	case row.arrived == model.RuleID(name):
		return "", false
	case row.guess:
		return "re-keyed to " + string(row.arrived) + ", a guess: no rule map says so", true
	}
	return "re-keyed to " + string(row.arrived), true
}

// switchCopies are the presets the lock holds as copied into the project:
// each is written again from To's presets, so an edit to it is lost.
func switchCopies(in SwitchInput) []string {
	var out []string
	for _, c := range in.Copied {
		out = append(out, "copied preset "+c.Name+": written again from "+in.To.name()+"'s presets, so an edit to the copy is lost")
	}
	return out
}
