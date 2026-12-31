package project

// gragas switch's plan (S28, S43, S71): what moving a project from the
// rulebook it pins to another one does, rule by rule, and to the project's
// skip lines, baselines and copied presets. The plan reads a rule map in the
// direction of the switch: the map the rulebook left publishes toward the
// one arrived at first, then the one the rulebook arrived at publishes
// toward the one left, read in reverse; either is used whole, never merged,
// and the plan names it and the side that published it. With neither, each
// rule is matched by its presets' bindings (a preset diff), and every match
// is marked a guess, never shown as a mapping, and moves and drops no record of
// the project's. The files a switch writes are the ones an upgrade does, named by
// the same function, and the baselines beside them.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// The sections of a switch's plan, in the order a person reads them. A
// section with nothing in it is left out.
const (
	SwitchMap     = "The rule map"
	SwitchRules   = "Rule by rule"
	SwitchWritten = "What is written where"
	SwitchRekeyed = "Re-keyed or orphaned"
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
	// Source is where its releases are read, as it may be shown.
	Source string
}

func (s SwitchSide) name() string { return s.Rulebook + " " + s.Version }

// SwitchInput is what a switch's plan is made of: the release left From and
// the release arrived at To; Guess, the preset diff a switch with no rule
// map matches a rule of From against To's rules by (nil matches none); and
// the pin's skip lines and the project's baselines.
type SwitchInput struct {
	From, To  SwitchSide
	Guess     func(left model.Rule, arrived []model.Rule) (model.RuleID, model.MapMark, bool)
	Skips     []model.Skip
	Baselines []model.BaselineRow
	// Changes are the pin's lines of change, and Values those whose setting To
	// gives another value: nobody is asked at a switch, so each is left open.
	Changes []model.PinChange
	Values  []ChangeValue
	// Words are the questions about the lines that word a rule, all left open.
	Words []WordsQuestion
	// Fingerprint is the one the lock takes for To, and Behind what stands
	// behind it, in the words init's plan uses.
	Fingerprint, Behind string
	// Engine says that the build could not be held to the gragas To asks for, none
	// where it was.
	Engine []string
	// Bumped is the version the pin's file names where it is not From's: a pin
	// moved past its lock. It is "" for one that names From.
	Bumped string
	// Publishers is the change of the publishers the pin names, nil for none: a
	// yes said for From's rulebook is none for To's.
	Publishers *PublishersMove
	// Taken is how many checks the yes takes by the publishers it names.
	Taken int
	// Placed is what becomes of the files the releases place in the project.
	Placed Placing
	// Own are the changes that write the files gragas keeps for git in its
	// folder, none when they are there.
	Own []model.Change
	// Files are the project's files the yes writes, and BaselinesFile the one
	// that holds Baselines.
	Files         UpgradeFiles
	BaselinesFile string
	// Left, where the pin lists several rulebooks, is the id a record of the
	// project's names as the rulebook left writes it, and false for a record the
	// switch leaves as it is. As is the id a rule of To is written by. Both are
	// nil for a pin of one (SwitchOfSeveral).
	Left func(name string) (string, bool)
	As   func(model.RuleID) model.RuleID
	// Stays is, for a pin of several, the id after the switch of the rule that
	// name names, where a rulebook that stays has it, and false for any other.
	Stays func(name string) (model.RuleID, bool)
	// Several is what the plan of a pin of several rulebooks adds.
	Several []string
}

// left is the name the rulebook left has for the record that names name.
func (in SwitchInput) left(name string) (string, bool) {
	if in.Left == nil {
		return name, true
	}
	return in.Left(name)
}

// stays is where the record that names name goes with a rulebook that stays.
func (in SwitchInput) stays(name string) (model.RuleID, bool) {
	if in.Stays == nil {
		return "", false
	}
	return in.Stays(name)
}

// as is the id the project writes the rule id of To by.
func (in SwitchInput) as(id model.RuleID) model.RuleID {
	if in.As == nil {
		return id
	}
	return in.As(id)
}

// SwitchMoves is what a switch does to the project's records.
type SwitchMoves struct {
	// Map is what the rules were matched by, as the lock's provenance names it:
	// the rulebook that published the map, or PresetDiff.
	Map string
	// Skips are the skip lines re-keyed. Every other line stays as it is.
	Skips []SkipMove
	// Changes are the lines of change re-keyed, as Skips are.
	Changes []ChangeMove
	// Baselines are the old findings of the record after the switch: each row
	// re-keyed or as it was, and none that is dropped, which only a rule map does.
	Baselines []model.BaselineRow
	// Rekeyed and Dropped are how many baselines are re-keyed and dropped, one
	// for a tool and a rule.
	Rekeyed, Dropped int
	changes          []model.Change
}

// switchRow is what one rule of From becomes in To: the rule arrived at and
// the mark, MapNone when nothing arrives; guess says a preset diff matched
// it, or matched it to nothing, so it is not a mapping. A guess whose bindings
// cannot be compared has no mark. also is what else of To a map says the rule
// becomes: it is said, and moves no record.
type switchRow struct {
	arrived model.RuleID
	mark    model.MapMark
	guess   bool
	also    []switchRow
}

// PlanSwitch is the plan of in: the pin and the lock moving from From to To,
// the map it read and who published it, what each rule of From becomes and
// each rule of To that nothing arrives at, each file the yes writes, the skip
// lines re-keyed or left, the baselines re-keyed, dropped or kept, and what
// becomes of each file the releases place. A guess moves no record.
func PlanSwitch(in SwitchInput) (model.Delta, []model.Section) {
	rows, source, _ := switchRows(in)
	moves := SwitchRecords(in)
	delta := model.Delta{Changes: []model.Change{
		{Entity: "pin", Field: "rulebook", Before: in.From.Rulebook, After: in.To.Rulebook},
		{Entity: "pin", Field: "version", Before: in.pinned(), After: in.To.Version},
		{Entity: "lock", Field: "release", Before: in.From.name(), After: in.To.name()},
	}}
	if in.From.Source != in.To.Source {
		delta.Changes = append(delta.Changes, model.Change{Entity: "pin", Field: "source", Before: in.From.Source, After: in.To.Source})
	}
	if in.Publishers != nil {
		delta.Changes = append(delta.Changes, in.Publishers.Change())
	}
	for _, m := range moves.Skips {
		delta.Changes = append(delta.Changes, m.change())
	}
	delta.Changes = append(delta.Changes, changeLines(moves.Changes, in.Values, in.Words)...)
	delta.Changes = append(append(append(delta.Changes, moves.changes...), in.Placed.Changes...), in.Own...)
	out := []model.Section{
		{Title: SwitchMap, Lines: slices.Concat([]string{source}, in.heldLine(), in.sourceLine(), in.Several, in.Engine)},
		{Title: SwitchRules, Lines: switchRuleLines(in, rows)},
		{Title: SwitchWritten, Lines: switchWritten(in, moves)},
	}
	if len(in.Values)+len(in.Words) > 0 {
		out = append(out, model.Section{Title: UpgradeValues, Lines: in.ValueLines(asHeld)})
	}
	if lines := switchRekeyed(in, rows); len(lines) > 0 {
		out = append(out, model.Section{Title: SwitchRekeyed, Lines: lines})
	}
	if len(in.Placed.Lines) > 0 {
		out = append(out, model.Section{Title: UpgradePlaced, Lines: in.Placed.LinesSaid(asHeld)})
	}
	return delta, out
}

// ValueLines says each open question of the switch, its words as say has them.
func (in SwitchInput) ValueLines(say func(string) string) []string {
	out := valueLines(in.Values, say)
	for _, q := range in.Words {
		out = append(out, q.said(say))
	}
	return out
}

// pinned is the version the pin's file names before the switch.
func (in SwitchInput) pinned() string {
	if in.Bumped != "" {
		return in.Bumped
	}
	return in.From.Version
}

// heldLine says what the lock holds To to, none where nothing is given.
func (in SwitchInput) heldLine() []string {
	if in.Fingerprint == "" {
		return nil
	}
	return []string{"release " + in.To.Version + " of " + in.To.Rulebook + " is held to fingerprint " + in.Fingerprint + ", " + in.Behind}
}

// sourceLine says where the project reads its releases after the yes, none where
// that stays.
func (in SwitchInput) sourceLine() []string {
	if in.From.Source == in.To.Source {
		return nil
	}
	return []string{"the project's releases are read from " + in.To.Source + " after the yes, and from " + in.From.Source + " before it"}
}

// switchWritten are the files the yes writes, in the words of an upgrade's
// plan, the baselines file before the pin.
func switchWritten(in SwitchInput, moves SwitchMoves) []string {
	own := in.Own
	if len(moves.changes) > 0 {
		own = append([]model.Change{{Entity: "file:" + in.BaselinesFile, After: baselinesMoved(moves)}}, own...)
	}
	return writtenLines(UpgradeInput{To: in.To.Version + " of " + in.To.Rulebook, Own: own, Files: in.Files, Placed: in.Placed,
		Moved: moves.Changes, Values: in.Values, Words: in.Words,
		Pin: &PinMove{File: in.Files.Pin, From: in.pinned()}, Publishers: in.Publishers, Taken: in.Taken}, moves.Skips, asHeld)
}

// baselinesMoved says how many baselines the switch re-keys and drops.
func baselinesMoved(m SwitchMoves) string {
	var out []string
	if m.Rekeyed > 0 {
		out = append(out, model.Plural(m.Rekeyed, "baseline")+" re-keyed")
	}
	if m.Dropped > 0 {
		out = append(out, strconv.Itoa(m.Dropped)+" dropped")
		if m.Rekeyed == 0 {
			out[0] = model.Plural(m.Dropped, "baseline") + " dropped"
		}
	}
	return strings.Join(out, ", ")
}

// SwitchRecords is what the switch in does to the project's skip lines and
// baselines, as its plan lists it, and what it matched the rules by.
func SwitchRecords(in SwitchInput) SwitchMoves {
	rows, _, by := switchRows(in)
	out := SwitchMoves{Map: by, Baselines: []model.BaselineRow{}, Changes: switchChanges(in, rows)}
	for i, s := range in.Skips {
		if s.Rule == "" {
			continue // a line of a tag, which names no rule to move
		}
		name, ok := in.left(s.Rule)
		if !ok {
			continue
		}
		// the written id is compared: in a pin of several the rulebook's name
		// is part of it, and changes where the rule's own id does not
		if to, _ := switchTo(in, rows, name); to != "" && string(in.as(to)) != s.Rule {
			to = in.as(to)
			out.Skips = append(out.Skips, SkipMove{At: i, Skip: s, To: to, Why: whyMoved(model.RuleID(s.Rule), " is ", to, in.To.name())})
		}
	}
	switchBaselines(in, rows, &out)
	return out
}

// switchBaselines puts into out the old findings of the record after the switch
// in, and what re-keys or drops one.
func switchBaselines(in SwitchInput, rows map[model.RuleID]switchRow, out *SwitchMoves) {
	// the record counts by tool, rule and file: a move is said once for a tool
	// and a rule, and rows that meet under one rule and file are added up
	said, at := map[[2]string]bool{}, map[baselineKey]int{}
	for _, b := range in.Baselines {
		to := model.RuleID(b.Rule)
		if id, ok := in.stays(b.Rule); ok {
			to = id
		} else if name, ok := in.left(b.Rule); ok {
			if mapped, _ := switchTo(in, rows, name); mapped != "" {
				to = in.as(mapped)
			} else if moved, _ := switchBaseline(in, rows, name); moved == "" {
				to = ""
			}
		}
		if to != model.RuleID(b.Rule) && !said[[2]string{b.Tool, b.Rule}] {
			said[[2]string{b.Tool, b.Rule}] = true
			change := model.Change{Entity: "baseline:" + b.Tool + ":" + b.Rule, Before: b.Rule}
			if to == "" {
				out.Dropped++
			} else {
				out.Rekeyed++
				change.Field, change.After = "rule", string(to)
			}
			out.changes = append(out.changes, change)
		}
		if to == "" {
			continue
		}
		b.Rule = string(to)
		if i, ok := at[keyOf(b)]; ok {
			out.Baselines[i].Count += b.Count
			continue
		}
		at[keyOf(b)] = len(out.Baselines)
		out.Baselines = append(out.Baselines, b)
	}
}

// switchChanges are the lines of change the switch re-keys.
func switchChanges(in SwitchInput, rows map[model.RuleID]switchRow) []ChangeMove {
	var out []ChangeMove
	for i, k := range in.Changes {
		name, ok := in.left(k.Rule)
		if !ok {
			continue
		}
		if to, _ := switchTo(in, rows, name); to != "" && string(in.as(to)) != k.Rule {
			to = in.as(to)
			out = append(out, ChangeMove{At: i, Line: k, To: to})
		}
	}
	return out
}

// switchRows is what each rule of From becomes, by its id, the line that
// names where that was read, and the name the lock's provenance keeps of it:
// the map From publishes toward To's rulebook, else the map To publishes
// toward From's read in reverse, else a preset diff. A rule of From no row of
// the map names is gone, as the map says nothing arrives at it, and so is one
// whose rows name only rules To does not hold or holds retired. Where several
// rows name it, as two of a map read in reverse may, it becomes the first one's
// rule, and the others' are its also. A row marked none leads nowhere, also one
// that names a rule all the same, so that rule is new. A map may name a rule by
// an id it had before.
func switchRows(in SwitchInput) (rows map[model.RuleID]switchRow, source, by string) {
	rows = map[model.RuleID]switchRow{}
	put := func(left, arrived model.RuleID, mark model.MapMark) {
		from, to := switchRuleOf(in.From.Rules, string(left)), switchRuleOf(in.To.Rules, string(arrived))
		first := rows[from]
		switch {
		case from == "" || to == "" || mark == model.MapNone || first.arrived == to:
		case first.arrived == "":
			rows[from] = switchRow{arrived: to, mark: mark}
		default:
			first.also = append(first.also, switchRow{arrived: to, mark: mark})
			rows[from] = first
		}
	}
	if m, ok := switchMapToward(in.From.Maps, in.To.Rulebook); ok {
		for _, r := range m.Rows {
			put(r.Left, r.Arrived, r.Mark)
		}
		return rows, "the rule map " + in.From.Rulebook + " publishes toward " + in.To.Rulebook + ", in release " + in.From.Version + ", used whole", in.From.Rulebook
	}
	if m, ok := switchMapToward(in.To.Maps, in.From.Rulebook); ok {
		for _, r := range m.Rows {
			put(r.Arrived, r.Left, switchReversed(r.Mark))
		}
		return rows, "the rule map " + in.To.Rulebook + " publishes toward " + in.From.Rulebook + ", in release " + in.To.Version +
			", read in reverse and used whole: a rule it marks tighter is weaker in this direction, and one it marks weaker tighter", in.To.Rulebook
	}
	for _, r := range in.From.Rules {
		rows[r.ID] = switchRow{mark: model.MapNone, guess: true}
		if in.Guess == nil {
			continue
		}
		if id, mark, ok := in.Guess(r, in.To.Rules); ok {
			rows[r.ID] = switchRow{arrived: id, mark: mark, guess: true}
		}
	}
	return rows, "no rule map: neither release publishes one between " + in.From.Rulebook + " and " + in.To.Rulebook +
		", so each rule is matched by its presets' bindings (a " + PresetDiff + "), and every match is a guess", PresetDiff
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
		for _, a := range row.also {
			reached[a.arrived] = true
			out = append(out, "also "+switchRuleLine(in, r.ID, a)+"; the project's skips, lines of change and baselines of "+string(r.ID)+" go to "+string(row.arrived)+" alone")
		}
	}
	for _, r := range in.To.Rules {
		if !reached[r.ID] && r.Status != model.Retired {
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
		why := "the rule map's mark for it is none that this gragas knows"
		if row.guess {
			why = "their bindings cannot be compared"
		}
		line = "not compared: " + l + " becomes " + a + ", and " + why
	}
	if row.guess {
		line = "a guess, " + line + ": no rule map says so, only their presets' bindings"
	}
	return line
}

// switchRuleOf is the id of the rule in force that rules hold under name, its
// id or an alias it keeps, as a skip, a baseline or a rule map may name it; ""
// when they hold none, or hold it retired.
func switchRuleOf(rules []model.Rule, name string) model.RuleID {
	r := indexRules(rules).find(model.RuleID(name))
	if r == nil || r.Status == model.Retired {
		return ""
	}
	return r.ID
}

// switchRekeyed are the lines of skip and then of change that the switch
// re-keys or leaves, then the baselines it re-keys, drops or keeps under a rule
// no map moves, each in the project's order. A record whose rule a map says is
// the same id in To is not listed.
func switchRekeyed(in SwitchInput, rows map[model.RuleID]switchRow) []string {
	var out []string
	say := func(of, written string, folders []string, does string) {
		name, ok := in.left(written)
		if !ok {
			return
		}
		_, line := switchSkip(in, rows, name, does)
		if to, _ := switchTo(in, rows, name); to != "" {
			if line = ""; string(in.as(to)) != written {
				line = "re-keyed to " + string(in.as(to))
			}
		}
		if line != "" {
			where := "the whole project"
			if len(folders) > 0 {
				where = strings.Join(folders, ", ")
			}
			out = append(out, of+" of "+written+" for "+where+": "+line)
		}
	}
	for _, s := range in.Skips {
		if s.Rule != "" { // a line of a tag names no rule to move
			say("skip", s.Rule, s.In, "it leaves out ")
		}
	}
	for _, k := range in.Changes {
		say("change", k.Rule, k.In, "it sets the value of ")
	}
	// one line for a tool and a rule, however many files the record holds
	said := map[string]bool{}
	for _, b := range in.Baselines {
		of := "baseline of " + b.Rule + " (" + b.Tool + ")"
		line := switchRecordSaid(in, rows, b.Rule)
		if line != "" && !said[of] {
			out, said[of] = append(out, of+": "+line), true
		}
	}
	return out
}

// switchRecordSaid is what the plan says of the old findings recorded under
// rule, "" for nothing.
func switchRecordSaid(in SwitchInput, rows map[model.RuleID]switchRow, rule string) string {
	if id, ok := in.stays(rule); ok {
		if string(id) == rule {
			return ""
		}
		return "re-keyed to " + string(id) + ", the rule of a rulebook that stays"
	}
	name, ok := in.left(rule)
	if !ok {
		return ""
	}
	_, line := switchBaseline(in, rows, name)
	if to, _ := switchTo(in, rows, name); to != "" {
		if line = ""; string(in.as(to)) != rule {
			line = "re-keyed to " + string(in.as(to))
		}
	}
	return line
}

// switchBaseline is what the switch makes of a baseline of the rule name: the
// name it has after it, "" for one that is dropped, and what the plan says of
// it, "" for nothing. Only a rule map drops one, by saying that nothing arrives
// at a rule From holds. Any other that moves to no rule stays as it is: a check
// counts a baseline and lets nothing through for it, so one dropped by a guess
// would hide what the project owes.
func switchBaseline(in SwitchInput, rows map[model.RuleID]switchRow, name string) (model.RuleID, string) {
	to, why := switchTo(in, rows, name)
	switch {
	case to == model.RuleID(name):
		return to, ""
	case to != "":
		return to, "re-keyed to " + string(to)
	}
	if id := switchRuleOf(in.From.Rules, name); id != "" && !switchRowOf(rows, id).guess {
		return "", "dropped: " + why
	}
	if here := switchRuleOf(in.To.Rules, name); here != "" {
		return model.RuleID(name), "kept, and in force: it counts for " + string(here) + " of " + in.To.name() +
			", which no rule map says is the rule it was recorded for (" + why + ")"
	}
	return model.RuleID(name), "kept: " + why
}

// switchSkip is what the switch makes of a line of skip or of change of the
// rule name, where does says what such a line does to a rule: the id
// it is re-keyed to, "" for a line that stays as it is, and what the plan says
// of it, "" for nothing. A line that stays is orphaned, unless To holds a rule
// in force under that very name: it then holds for a rule no map says is the
// one it was written for, and the plan says that.
func switchSkip(in SwitchInput, rows map[model.RuleID]switchRow, name, does string) (model.RuleID, string) {
	to, why := switchTo(in, rows, name)
	switch {
	case to == model.RuleID(name):
		return "", ""
	case to != "":
		return to, "re-keyed to " + string(to)
	}
	if here := switchRuleOf(in.To.Rules, name); here != "" {
		return "", "kept, and in force: " + does + string(here) + " of " + in.To.name() +
			", which no rule map says is the rule it was written for (" + why + ")"
	}
	return "", "orphaned, and kept: " + why
}

// switchTo is the rule of To a record of the rule name moves to, as a rule map
// says it, or "" and why it moves to none. A guess moves no record: it would
// leave out, or count, a rule nobody chose (S71).
func switchTo(in SwitchInput, rows map[model.RuleID]switchRow, name string) (to model.RuleID, why string) {
	id := switchRuleOf(in.From.Rules, name)
	if id == "" {
		return "", in.From.name() + " holds no rule " + name + " in force"
	}
	row := switchRowOf(rows, id)
	switch {
	case row.guess && row.mark == model.MapNone:
		return "", "a guess finds nothing in " + in.To.name() + " for " + string(id) + ", and no rule map says there is none"
	case row.mark == model.MapNone:
		return "", "nothing in " + in.To.name() + " arrives at " + string(id)
	case row.guess:
		return "", "a guess says " + string(id) + " is " + string(row.arrived) + ", and no rule map does"
	}
	return row.arrived, ""
}
