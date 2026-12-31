package project

// The pairs a switch writes, and what it says is lost by them (S28, S43). A
// pair is what a rule map's row or --same says: the decisions and the recorded
// findings of a rule left count for a rule arrived at. It is written as the
// pin's same, so a line stays as it is written; only a name that the release
// arrived at gives to another rule is written anew.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Named is an id of a rule as a line or a record of the project writes it, and
// where.
type Named struct{ Where, Name string }

// joined are the rules arrived at, each by the id the project writes it by.
func (in SwitchInput) joined() []model.Rule {
	if in.Joined != nil {
		return in.Joined
	}
	return in.To.Rules
}

// leftName is the name the rulebook left has for the record that names written,
// also where the pin already pairs written with a rule of that rulebook.
func (in SwitchInput) leftName(written string) (string, bool) {
	for _, p := range in.Pinned {
		if p.Old == written {
			return in.left(p.New)
		}
	}
	return in.left(written)
}

// LeftRule is the rule of the rulebook left that a line of the project names
// by written, and the id the project would write the rule it arrives at by,
// "" where it arrives at none. ok is false where written names no rule left.
func LeftRule(in SwitchInput) func(written string) (arrived model.RuleID, ok bool) {
	rows, _, _ := switchRows(in)
	return func(written string) (model.RuleID, bool) {
		name, ok := in.leftName(written)
		if !ok || switchRuleOf(in.From.Rules, name) == "" {
			return "", false
		}
		to, _ := switchTo(in, rows, name)
		if to == "" {
			return "", true
		}
		return in.as(to), true
	}
}

// CheckSame refuses a pair of --same that names no rule of the rulebook left,
// no rule in force of the one arrived at, a rule left twice, or one rule
// twice, by whatever id.
func CheckSame(in SwitchInput) error {
	seen := map[model.RuleID]bool{}
	for _, p := range in.Same {
		var id, to model.RuleID
		if name, ok := in.leftName(p.Old); ok {
			id = switchRuleOf(in.From.Rules, name)
		}
		if r := indexRules(in.To.Rules).find(model.RuleID(p.New)); r != nil && checked(r.Status) {
			to = r.ID
		}
		switch {
		case id == "":
			return fmt.Errorf("--same %s=%s: %s holds no rule %s in force", p.Old, p.New, in.From.name(), p.Old)
		case to == "":
			return fmt.Errorf("--same %s=%s: %s holds no rule %s in force", p.Old, p.New, in.To.name(), p.New)
		case id == to:
			return errors.New("--same " + p.Old + "=" + p.New + " pairs a rule with its own id: take out the line that means the new rule, and write it again after the switch")
		case seen[id]:
			return errors.New("--same names " + p.Old + " twice: one rule takes its decisions")
		}
		seen[id] = true
	}
	return nil
}

// typedRows puts each pair of --same into rows, before what a map says: the
// rules a map named for that rule are then its also.
func typedRows(in SwitchInput, rows map[model.RuleID]switchRow) {
	for _, p := range in.Same {
		name, ok := in.leftName(p.Old)
		if !ok {
			continue
		}
		from, to := switchRuleOf(in.From.Rules, name), switchRuleOf(in.To.Rules, p.New)
		if from == "" || to == "" {
			continue
		}
		was := rows[from]
		row := switchRow{arrived: to, mark: model.MapSame, typed: true}
		if was.arrived != "" {
			for _, a := range append([]switchRow{{arrived: was.arrived, mark: was.mark}}, was.also...) {
				if a.arrived != to {
					row.also = append(row.also, a)
				}
			}
		}
		rows[from] = row
	}
}

// rewrites says that a line naming written must be written anew, as to: the
// release arrived at gives the name to another rule, or the name holds the
// name of the rulebook left.
func (in SwitchInput) rewrites(written string, to model.RuleID) bool {
	if written == string(to) {
		return false
	}
	if _, _, booked := model.RuleID(written).Booked(); booked {
		return true
	}
	other := indexRules(in.joined()).find(model.RuleID(written))
	return other != nil && other.ID != to
}

// switchPairs is the pin's same after the switch: a pair for each name of a
// rule left that arrives under another id and that the release arrived at
// gives to no rule, and each pair the pin holds for a rulebook that stays.
func switchPairs(in SwitchInput, rows map[model.RuleID]switchRow) []model.PinPair {
	var out []model.PinPair
	var names []string
	for _, p := range in.Pinned {
		if _, ok := in.left(p.New); !ok {
			out = append(out, p)
			continue
		}
		names = append(names, p.Old)
	}
	names = append(names, in.written()...)
	arrived := indexRules(in.joined())
	for _, n := range names {
		name, ok := in.leftName(n)
		if !ok || slices.ContainsFunc(out, func(p model.PinPair) bool { return p.Old == n }) {
			continue
		}
		to, _ := switchTo(in, rows, name)
		if to == "" {
			continue
		}
		if _, _, booked := model.RuleID(n).Booked(); booked || arrived.find(model.RuleID(n)) != nil {
			continue
		}
		if as := string(in.as(to)); as != n {
			out = append(out, model.PinPair{Old: n, New: as})
		}
	}
	return out
}

// written are the names the project writes, or would write, a rule by.
func (in SwitchInput) written() []string {
	var names []string
	for _, r := range in.From.Rules {
		written := string(r.ID)
		if in.Names != nil {
			written = in.Names[r.ID]
		}
		if written != "" {
			names = append(names, written)
		}
	}
	for _, n := range in.Named {
		names = append(names, n.Name)
	}
	for _, k := range in.Skips {
		names = append(names, k.Rule)
	}
	for _, k := range in.Changes {
		names = append(names, k.Rule)
	}
	for _, b := range in.Baselines {
		names = append(names, b.Rule)
	}
	return names
}

// LeftHolds says whether a line of the project names a rule that the rulebook
// left holds or held, by its id or an earlier one.
func LeftHolds(in SwitchInput) func(written string) bool {
	return func(written string) bool {
		name, ok := in.leftName(written)
		return ok && indexRules(in.From.Rules).find(model.RuleID(name)) != nil
	}
}

// switchUnplaced is a line for each place of the project that names a rule
// left which arrives at none, in the order they were given.
func switchUnplaced(in SwitchInput, rows map[model.RuleID]switchRow) []string {
	var out []string
	for _, n := range in.Named {
		name, ok := in.leftName(n.Name)
		if !ok || switchRuleOf(in.From.Rules, name) == "" {
			continue
		}
		if to, _ := switchTo(in, rows, name); to != "" {
			continue
		}
		if line := n.Where + " names " + n.Name + ", and no rule of " + in.To.name() + " takes it"; !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return out
}

// rekeyedSkips is skips with the rule each of moves gives.
func rekeyedSkips(skips []model.Skip, moves []SkipMove) []model.Skip {
	out := slices.Clone(skips)
	for _, m := range moves {
		out[m.At].Rule = string(m.To)
	}
	return out
}

// statements are the two rules of a typed pair, as their releases state them.
func statements(in SwitchInput, left, arrived model.RuleID) string {
	of := func(rules []model.Rule, id model.RuleID) string {
		if r := indexRules(rules).find(id); r != nil {
			return strings.TrimSuffix(strings.Join(strings.Fields(r.Statement), " "), ".")
		}
		return ""
	}
	return string(left) + " says \"" + of(in.From.Rules, left) + "\"; " + string(arrived) + " says \"" + of(in.To.Rules, arrived) + "\""
}
