package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Listing is what ListRules asks about each rule. Applies and NotHeld are
// SumHolds's, so the list and the counts agree.
type Listing struct {
	Applies func(model.Rule) bool
	NotHeld func(model.RuleID, model.Binding) string
	// Recorded says a binding is shown by a recorded run.
	Recorded func(model.Binding) bool
	// Waits are the places a binding waits for, as status says them.
	Waits func(model.RuleID, model.Binding) []string
	// LeftOut says the project leaves the rule out with no last day.
	LeftOut func(model.RuleID) bool
	// Parts are the parts the project takes.
	Parts []string
}

// ListRules is each active and trial rule that applies, is left out or is of a
// part the project does not take, once, in the book's order. A rule of a taken
// part that applies to no folder is not listed, as it is not counted.
func ListRules(rules []model.Rule, ask Listing) []model.ListedRule {
	out := []model.ListedRule{}
	for _, r := range rules {
		// a project's own drafts are listed, a rulebook's proposals are not
		if r.Status != model.Active && r.Status != model.Trial && (!r.Own || r.Status != model.Proposed) {
			continue
		}
		row := model.ListedRule{Rule: r.ID, Strength: r.Strength, Status: r.Status, NoTool: NoTool(r), Own: r.Own}
		part, _, _ := strings.Cut(string(r.ID), ".")
		switch {
		case ask.LeftOut(r.ID):
			row.State = model.StateLeftOut
		case ask.Applies(r):
			row.State, row.Partial, row.Why = waitingOr(r, ask)
		case !slices.Contains(ask.Parts, part):
			row.State = model.StateNotTaken
		default:
			continue
		}
		out = append(out, row)
	}
	return out
}

// waitingOr is stateOf's word where a binding waits for a place the pin doesn't
// name: a rule nothing else holds is waiting for it, and one that another
// binding holds is held in part.
func waitingOr(r model.Rule, ask Listing) (state model.RuleState, partial bool, why string) {
	var places []string
	for _, b := range r.Bindings {
		if b.Rung < model.MaxRung && b.Severity != model.SeverityOff {
			places = append(places, ask.Waits(r.ID, b)...)
		}
	}
	notHeld := ask.NotHeld
	ask.NotHeld = func(id model.RuleID, b model.Binding) string {
		if len(ask.Waits(id, b)) > 0 {
			return "it waits for a place"
		}
		return notHeld(id, b)
	}
	state, partial, why = stateOf(r, ask)
	switch {
	case len(places) == 0:
	case state == model.StateChecked || state == model.StateRecorded:
		partial = true
	case state == model.StateNotChecked:
		slices.Sort(places)
		return model.StateWaiting, false, strings.Join(slices.Compact(places), ", ")
	}
	return state, partial, why
}

// readersRule is why a rule with a reader and no tool is text only.
const readersRule = "a reader judges it"

// stateOf is the list's word for a rule that applies, from HoldOf's.
func stateOf(r model.Rule, ask Listing) (state model.RuleState, partial bool, why string) {
	notHeld := func(b model.Binding) string { return ask.NotHeld(r.ID, b) }
	word, why := HoldOf(r, notHeld)
	switch word {
	case HoldHeld, HoldHalf:
		linter := r
		linter.Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), ask.Recorded)
		if by, _ := HoldOf(linter, notHeld); by == HoldHeld || by == HoldHalf {
			return model.StateChecked, word == HoldHalf, ""
		}
		return model.StateRecorded, word == HoldHalf, ""
	case HoldReader:
		return model.StateTextOnly, false, readersRule
	case HoldOpen:
	}
	if why == OpenUnbound {
		return model.StateTextOnly, false, why
	}
	return model.StateNotChecked, false, why
}
