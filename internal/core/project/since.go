package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Standings is what a release and a pin's own lines say of each active and
// trial rule, with no run of any tool: the four things --since compares.
// take, leftOut and differences are the pin's, parts the parts it takes.
func Standings(rules []model.Rule, parts []string, take []model.Take, leftOut func(model.RuleID) bool, differences func(model.RuleID) []model.RuleDifference) map[model.RuleID]model.RuleStanding {
	out := map[model.RuleID]model.RuleStanding{}
	for _, r := range rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		s := model.RuleStanding{Taken: model.TakenYes, Strength: r.Strength, Status: r.Status, Differences: differences(r.ID)}
		part := r.ID.Part()
		switch {
		case leftOut(r.ID):
			s.Taken = model.TakenLeftOut
		case !slices.Contains(parts, part), !takes(take, r):
			s.Taken = model.TakenNot
		}
		out[r.ID] = s
	}
	return out
}

// takes says whether take, the pin's lines, takes r somewhere: all rules do
// where the project has none, as a package's line only adds to the project's.
func takes(take []model.Take, r model.Rule) bool {
	return !slices.ContainsFunc(take, func(k model.Take) bool { return k.Package == "" }) || slices.ContainsFunc(take, func(k model.Take) bool { return LineNames(r, k.Rule, k.Subject) })
}

// Since is the rows of the rules that stand otherwise now than at the ref, the
// gone ones among them, by id. A row's state is
// listed's, "" where listed has none. listed is nil where a tool could not be
// asked: then what changed is still known, and so is the state the pin alone
// says, left out or not taken; a rule that is taken has state unknown.
func Since(listed []model.ListedRule, now, was map[model.RuleID]model.RuleStanding) []model.ListedRule {
	states := map[model.RuleID]model.ListedRule{}
	for _, row := range listed {
		states[row.Rule] = row
	}
	out := []model.ListedRule{}
	for id, s := range now {
		before, had := was[id]
		if had && sameStanding(before, s) {
			continue
		}
		row, ok := states[id]
		if !ok {
			row = model.ListedRule{Rule: id, From: s.From, Strength: s.Strength, Status: s.Status, Differences: s.Differences}
			if listed == nil {
				row.State = pinState(s.Taken)
			}
		}
		row.Now = &s
		if had {
			row.Was = &before
		}
		out = append(out, row)
	}
	for id, before := range was {
		if _, here := now[id]; !here {
			out = append(out, model.ListedRule{Rule: id, From: before.From, Strength: before.Strength, Status: before.Status, State: model.StateGone, Was: &before})
		}
	}
	slices.SortFunc(out, func(a, b model.ListedRule) int { return strings.Compare(string(a.Rule), string(b.Rule)) })
	return out
}

// pinState is a row's state by the pin alone.
func pinState(taken string) model.RuleState {
	switch taken {
	case model.TakenLeftOut:
		return model.StateLeftOut
	case model.TakenNot:
		return model.StateNotTaken
	}
	return model.StateUnknown
}

func sameStanding(a, b model.RuleStanding) bool {
	return a.Taken == b.Taken && a.Strength == b.Strength && a.Status == b.Status && model.SameDifferences(a.Differences, b.Differences)
}
