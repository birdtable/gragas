package lifecycle

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// PlanRulePair plans one more example pair listed by a rule the rulebook
// owns: a record in the rule's pairs, and one history entry. The pair's
// files are not the context's: the caller writes them beside the plan. A pair
// the rule lists already with the same target plans nothing here, so an
// identical second run ends "done, nothing to do"; one it lists as another
// target is refused, since a pair's number names one pair.
func PlanRulePair(b model.Book, r model.AddPair, _ Moment) (Plan, error) {
	rule, err := ruleOf(b, r.ID)
	if err != nil {
		return Plan{}, err
	}
	switch {
	case rule.Status == model.Retired && rule.Origin == model.Imported:
		return Plan{}, refuse("bring it back with gragas rule restore "+r.ID, "%s is retired, and a retired rule takes no new pair", r.ID)
	case rule.Origin == model.Imported:
		return Plan{}, refuse("add the pair in the rulebook the rule is imported from", "%s is an imported rule, and a pair is added where its rule is written", r.ID)
	case !slices.Contains(model.TargetTypes(), r.Target):
		return Plan{}, refuse("choose one of "+joinTargets(), "the target %q of the pair is not one of %s", r.Target, joinTargets())
	case r.Number < 0:
		return Plan{}, refuse("give a number from 1, or leave --number out for the next free one", "the pair number %d is not a number from 1", r.Number)
	}
	n := r.Number
	if n == 0 {
		n = NextPair(rule, r.Taken)
	}
	if i := slices.IndexFunc(rule.Pairs, func(p model.Pair) bool { return p.Number == n }); i >= 0 {
		if have := rule.Pairs[i].Target; have != r.Target {
			return Plan{}, refuse("give another --number, or leave it out for the next free one", "%s lists pair %d already, as %s", r.ID, n, have)
		}
		return nothing("pair", rule, fmt.Sprintf("%s lists pair %d as %s already", r.ID, n, r.Target)), nil
	}
	entity := "rule:" + r.ID
	before := lifecycleOf(rule)
	d := model.Delta{Changes: []model.Change{{Entity: entity, Field: "pairs{}", After: pairRecord(model.Pair{Number: n, Target: r.Target})}}}
	changes := []string{fmt.Sprintf("pair %d of %s: its %s examples", n, r.ID, r.Target)}
	written := []string{fmt.Sprintf("%s: lists pair %d of %s", r.Files.Rules, n, r.ID), r.Files.History + ": appends one entry (pair)"}
	return Plan{Delta: d, Record: Record{Kind: "pair", Entity: entity, Before: &before, After: before},
		Sections: sections(changes, written, "none: a pair binds nothing until a binding names it")}, nil
}

// NextPair is the number a new pair of rule takes: one past the highest the
// rule lists and the highest of taken, the folders pairs/<id>/ holds, so a
// folder that is there unlisted is never written over.
func NextPair(rule model.Rule, taken []int) int {
	most := 0
	for _, p := range rule.Pairs {
		most = max(most, p.Number)
	}
	for _, t := range taken {
		most = max(most, t)
	}
	return most + 1
}

// pairRecord is a pair as the record editor writes it, a line to a field.
func pairRecord(p model.Pair) string {
	return fmt.Sprintf("number: %d\ntarget: %s", p.Number, scalar(string(p.Target)))
}

// WithWritten is p with lines added to what it writes where: the files a
// caller writes beside the plan's own, such as a pair's examples. A plan that
// writes nothing yet gains the section.
func WithWritten(p Plan, lines []string) Plan {
	if len(lines) == 0 {
		return p
	}
	p.Sections = slices.Clone(p.Sections)
	for i, s := range p.Sections {
		if s.Title == secWritten {
			p.Sections[i].Lines = append(slices.Clone(s.Lines), lines...)
			return p
		}
	}
	p.Sections = append(p.Sections, model.Section{Title: secWritten, Lines: lines})
	return p
}
