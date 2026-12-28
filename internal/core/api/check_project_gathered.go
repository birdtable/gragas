package coreapi

// A must rule in force that nothing judged is red, in one finding for every
// kind of check. Each judge says what it left unjudged, and here alone that is
// gathered.

import (
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// unjudgedRule is a must rule in force that nothing judged: what is missing,
// and what the project adds so that it is judged.
type unjudgedRule struct {
	id           model.RuleID
	missing, add string
}

// wholeClears are the rules that a row of the exemptions file for the whole
// project stands for, one with no path, "." or "./". A row with any other
// path, one that is no text included, leaves its rule. Each value is what
// stands.
func wholeClears(src fs.FS, today string) map[model.RuleID]string {
	out := map[model.RuleID]string{}
	if data, err := fs.ReadFile(src, project.ExemptionsFile); err == nil {
		eachLive(data, today, func(rule, _ string, row *ordered.Map) {
			if at, set := row.Get("path"); !set || at == "." || at == "./" {
				out[model.RuleID(rule)] = "a row of " + project.ExemptionsFile
			}
		})
	}
	return out
}

// wholeWaivers adds to clears each rule of book that a waiver of the whole
// project stands for.
func wholeWaivers(clears map[model.RuleID]string, book model.Book, waivers []model.Waiver, today string) map[model.RuleID]string {
	out := maps.Clone(clears)
	for _, r := range book.Rules {
		if slices.ContainsFunc(waivers, func(w model.Waiver) bool { return project.WaiverMisses(w, r.ID, "", today) == "" }) {
			out[r.ID] = "a waiver"
		}
	}
	return out
}

// noRow is the lookup that clears no rule, for a list that says what it clears.
func noRow(string) (string, bool) { return "", false }

// cleared says of a rule that what clears it, if anything does.
func cleared(exempt []string, id model.RuleID, clears map[model.RuleID]string) ([]string, bool) {
	by, ok := clears[id]
	if ok {
		exempt = addNew(exempt, []string{string(id) + " is not judged, and " + by + " stands for it"})
	}
	return exempt, ok
}

// unheldRules are the must rules in force that a tool of the bindings in play
// holds, where why says that no installed build could be looked for: which of
// them a build holds is not known, so none reads as judged.
func unheldRules(book model.Book, inPlay []audit.Binding, why string, clears map[model.RuleID]string) ([]unjudgedRule, []string) {
	var out []unjudgedRule
	var exempt []string
	for _, id := range mustHeldBy(book, inPlay, toolsInPlay(inPlay), noRow) {
		var ok bool
		if exempt, ok = cleared(exempt, id, clears); !ok {
			out = append(out, unjudgedRule{id, why, "mend what this names, then run the check again"})
		}
	}
	return out, exempt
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
		found = append(found, unjudgedRule{model.RuleID(r.id), "no run recorded", "recorded on the rule's row of " + file + " (add the row where there is none), or a waiver for the rule whose path is " + file})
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
func unplacedRules(book model.Book, inPlay []audit.Binding, by pluginTools, out model.ProjectCheck, elsewhere func(model.RuleID) bool, clears map[model.RuleID]string) ([]unjudgedRule, []string) {
	f, err := newPlaceFill(book, by.pinned)
	if err != nil {
		return nil, nil
	}
	var found []unjudgedRule
	var exempt []string
	for _, id := range mustHeldBy(book, inPlay, toolsInPlay(inPlay), noRow) {
		r := string(id)
		if elsewhere(id) ||
			slices.ContainsFunc(out.ProjectChecks, func(row model.HeldRow) bool { return row.Rule == r }) ||
			slices.ContainsFunc(out.Recorded, func(row model.RecordedRow) bool { return row.Rule == r && row.State != model.RecordedIsNotChecked }) {
			continue
		}
		if places := waitedFor(book, id, by.waits, f.places); len(places) > 0 {
			var ok bool
			if exempt, ok = cleared(exempt, id, clears); ok {
				continue
			}
			list := strings.Join(places, ", ")
			found = append(found, unjudgedRule{id, "waits for " + list, "name " + list + " in the pin's places, or write a waiver of the rule for the whole project"})
		}
	}
	return found, exempt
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

// notJudgedByAny adds the one finding that lists every rule of rules, each counted
// once with everything it lacks, all of which it needs; rules that lack the same are
// named together.
func notJudgedByAny(out model.ProjectCheck, rules []unjudgedRule) model.ProjectCheck {
	var ids []model.RuleID
	missing, add := map[model.RuleID][]string{}, map[model.RuleID][]string{}
	for _, r := range rules {
		if missing[r.id] == nil {
			ids = append(ids, r.id)
		}
		missing[r.id], add[r.id] = addNew(missing[r.id], []string{r.missing}), addNew(add[r.id], []string{r.add})
	}
	if len(ids) == 0 {
		return out
	}
	type lack struct{ missing, add string }
	var order []lack
	named := map[lack][]string{}
	for _, id := range ids {
		k := lack{strings.Join(missing[id], " and "), strings.Join(add[id], " and ")}
		if len(add[id]) > 1 {
			k.add = "all of these: " + k.add
		}
		if named[k] == nil {
			order = append(order, k)
		}
		named[k] = append(named[k], string(id))
	}
	said := make([]string, 0, len(order))
	adds := make([]string, 0, len(order))
	for _, k := range order {
		said = append(said, strings.Join(named[k], ", ")+": "+k.missing)
		if !slices.Contains(adds, k.add) {
			adds = append(adds, k.add)
		}
	}
	head := strconv.Itoa(len(ids)) + " must rules are not judged"
	if len(ids) == 1 {
		head = "1 must rule is not judged"
	}
	f := gateFinding(model.GateNotJudged, "must rules", "", 0, head+": "+strings.Join(said, "; "), strings.Join(adds, "; "))
	f.Counts = len(ids)
	if len(ids) == 1 {
		f = ruleFinding(named[order[0]][0], f)
	}
	out.Findings = append(out.Findings, f)
	return out
}

// notListed are the unread rules that the finding of rules does not list, so a
// rule that is in both is counted once.
func notListed(unread []model.RuleID, rules []unjudgedRule) []model.RuleID {
	return slices.DeleteFunc(slices.Clone(unread), func(id model.RuleID) bool {
		return slices.ContainsFunc(rules, func(r unjudgedRule) bool { return r.id == id })
	})
}
