package coreapi

// A must rule in force that nothing judged is red, in one finding for every
// kind of check. Each judge says what it left unjudged, and here alone that is
// gathered.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// unjudgedRule is a must rule in force that nothing judged: what is missing,
// and what the project adds so that it is judged.
type unjudgedRule struct {
	id           model.RuleID
	missing, add string
}

// unheldRules are the must rules in force that a tool of the bindings in play
// holds, where why says that no installed build could be looked for: which of
// them a build holds is not known, so none reads as judged.
func unheldRules(book model.Book, inPlay []audit.Binding, why string, waived func(rule string) (string, bool)) []unjudgedRule {
	var out []unjudgedRule
	for _, id := range mustHeldBy(book, inPlay, toolsInPlay(inPlay), waived) {
		out = append(out, unjudgedRule{id, why, "mend what this names, then run the check again"})
	}
	return out
}

// unrecordedRules are the must rules in force, at a run point this run has
// reached, that only a recorded run would show and that no row asks one for. A
// row that asks is the recorded run's own finding, and a rule that a run or
// another of its bindings judged (elsewhere) is out.
func unrecordedRules(rules []recordedRule, out model.ProjectCheck, elsewhere func(model.RuleID) bool, file string, reached func(model.RunPoint) bool, waived func(rule string) (string, bool)) ([]unjudgedRule, []string) {
	var found []unjudgedRule
	var exempt []string
	for _, r := range rules {
		rows := slices.DeleteFunc(slices.Clone(out.Recorded), func(row model.RecordedRow) bool { return row.Rule != r.id })
		switch {
		case !r.must || !reached(r.point) || len(rows) == 0:
			continue
		case slices.ContainsFunc(rows, func(row model.RecordedRow) bool { return row.Asked || row.State != model.RecordedIsNotChecked }):
			continue
		case elsewhere(model.RuleID(r.id)):
			continue
		}
		if _, ok := waived(r.id); ok {
			exempt = addNew(exempt, []string{r.id + " has no run recorded, and a waiver stands for it"})
			continue
		}
		found = append(found, unjudgedRule{model.RuleID(r.id), "no run recorded", "recorded on the rule's row of " + file + " (add the row where there is none), or a waiver for the rule"})
	}
	return found, exempt
}

// judgedElsewhere is whether a binding of the rule that is no recorded one was
// compared, held or not: one that is not held has its own finding.
func judgedElsewhere(from holdsFrom) func(model.RuleID) bool {
	notHeld := notHeldIn(from)
	return func(id model.RuleID) bool {
		return slices.ContainsFunc(from.book.Rules, func(r model.Rule) bool {
			return r.ID == id && slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
				if proof.IsRecorded(b) {
					return false
				}
				why := notHeld(id, b)
				return why != whyUncompared && why != whyNoTool && !strings.HasSuffix(why, whyConfigLeft)
			})
		})
	}
}

// unplacedRules are the must rules in force that wait for a place the pin does
// not name, and that nothing else judged: no tool read, no row of the project's
// checks and no recorded run.
func unplacedRules(book model.Book, inPlay []audit.Binding, waits map[waitingBinding]bool, pinned map[string]any, out model.ProjectCheck, elsewhere func(model.RuleID) bool, waived func(rule string) (string, bool)) []unjudgedRule {
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return nil
	}
	var found []unjudgedRule
	for _, id := range mustHeldBy(book, inPlay, toolsInPlay(inPlay), waived) {
		r := string(id)
		if elsewhere(id) ||
			slices.ContainsFunc(out.ProjectChecks, func(row model.HeldRow) bool { return row.Rule == r }) ||
			slices.ContainsFunc(out.Recorded, func(row model.RecordedRow) bool { return row.Rule == r && row.State != model.RecordedIsNotChecked }) {
			continue
		}
		if places := waitedFor(book, id, waits, f.places); len(places) > 0 {
			list := strings.Join(places, ", ")
			found = append(found, unjudgedRule{id, "waits for " + list, "name " + list + " in the pin's places"})
		}
	}
	return found
}

// waitedFor are the places that a waiting binding of the rule waits for.
func waitedFor(book model.Book, id model.RuleID, waits map[waitingBinding]bool, named map[string]link.Place) []string {
	var out []string
	for _, rule := range book.Rules {
		if rule.ID != id {
			continue
		}
		for _, bd := range rule.Bindings {
			if bd.Fills == nil || !waits[waitingBinding{string(id), bd.Tool, bd.Key}] {
				continue
			}
			filled, err := link.Fill(bd.Options, bd.Fills, named)
			if err != nil {
				continue
			}
			for _, place := range filled.Waits {
				if !slices.Contains(out, place) {
					out = append(out, place)
				}
			}
		}
	}
	return out
}

// toolsInPlay are the tools of the bindings, each as often as it has one.
func toolsInPlay(bs []audit.Binding) []string {
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.Tool)
	}
	return out
}

// notJudgedByAny adds the one finding that lists every rule of rules, each once,
// those with the same thing missing named together.
func notJudgedByAny(out model.ProjectCheck, rules []unjudgedRule) model.ProjectCheck {
	type lack struct{ missing, add string }
	var order []lack
	named := map[lack][]string{}
	seen := map[model.RuleID]bool{}
	for _, r := range rules {
		if seen[r.id] {
			continue
		}
		seen[r.id] = true
		k := lack{r.missing, r.add}
		if named[k] == nil {
			order = append(order, k)
		}
		named[k] = append(named[k], string(r.id))
	}
	if len(seen) == 0 {
		return out
	}
	said := make([]string, 0, len(order))
	adds := make([]string, 0, len(order))
	for _, k := range order {
		said = append(said, strings.Join(named[k], ", ")+": "+k.missing)
		if !slices.Contains(adds, k.add) {
			adds = append(adds, k.add)
		}
	}
	head := strconv.Itoa(len(seen)) + " must rules are not judged"
	if len(seen) == 1 {
		head = "1 must rule is not judged"
	}
	f := gateFinding(model.GateNotJudged, "must rules", "", 0, head+": "+strings.Join(said, "; "), strings.Join(adds, "; "))
	f.Counts = len(seen)
	if len(seen) == 1 {
		f = ruleFinding(named[order[0]][0], f)
	}
	out.Findings = append(out.Findings, f)
	return out
}
