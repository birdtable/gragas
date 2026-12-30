package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// mustOnly marks as advisory each finding of a rule that is no must rule in
// force: a should or may rule, or a rule on trial (S40). Only the kinds that
// say a rule is not held are so marked, and a finding whose rule the book does
// not have keeps failing.
func mustOnly(book model.Book, findings []model.GateFinding) {
	held := []model.GateKind{model.GateToolConfig, model.GateTierContract, model.GateProjectCheckMissing, model.GateNotJudged}
	// a new weaker line fails for a should and a may rule too
	soft, trial := map[model.RuleID]bool{}, map[model.RuleID]bool{}
	for _, r := range book.Rules {
		if softRule(r) {
			for _, id := range append([]model.RuleID{r.ID}, r.Aliases...) {
				soft[id], trial[id] = true, r.Status == model.Trial
			}
		}
	}
	for i, f := range findings {
		if soft[f.Rule] && slices.Contains(held, f.Kind) && (!f.New || trial[f.Rule]) {
			findings[i].Advisory = true
		}
	}
}

// softRule says r fails no run: a should, a may or a trial one.
func softRule(r model.Rule) bool {
	return r.Strength == model.Should || r.Strength == model.May || r.Status == model.Trial
}

// mustHeldBy are the must rules in force that one of the tools holds by a
// binding in play, less those a live exception waives.
func mustHeldBy(book model.Book, inPlay []audit.Binding, tools []string, waived func(rule string) (string, bool)) []model.RuleID {
	held := map[string]bool{}
	for _, b := range inPlay {
		if slices.Contains(tools, b.Tool) {
			held[b.Rule] = true
		}
	}
	var out []model.RuleID
	for _, r := range book.Rules {
		if _, ok := waived(string(r.ID)); !ok && r.Strength == model.Must && r.Status == model.Active && held[string(r.ID)] {
			out = append(out, r.ID)
		}
	}
	return out
}

// unbuiltRows is a row for each tool of tools whose installed build was not
// found and which holds a rule of unread. Installing the project's packages
// ends it, so the row names the tool and ends the run "not ready".
func unbuiltRows(book model.Book, inPlay []audit.Binding, tools []string, unread []model.RuleID, version string) []model.NotChecked {
	var rows []model.NotChecked
	for _, tool := range slices.Compact(slices.Clone(tools)) {
		var ids []string
		for _, id := range mustHeldBy(book, inPlay, []string{tool}, noRow) {
			if slices.Contains(unread, id) {
				ids = append(ids, string(id))
			}
		}
		if len(ids) == 0 {
			continue
		}
		bindings := 0
		for _, b := range inPlay {
			if b.Tool == tool {
				bindings++
			}
		}
		rows = append(rows, model.NotChecked{Tool: tool, Bindings: bindings, Cause: model.CauseBuild,
			Msg: tool + ": no installed build of release " + version + " was found; install the project's packages; not judged: " + strings.Join(ids, ", ")})
	}
	return rows
}

// unheldRules is a finding for each must rule in force that a tool of the
// bindings in play holds, where why says that no installed build could be
// looked for: which of them a build holds is not known, so none reads as judged.
func unheldRules(book model.Book, inPlay []audit.Binding, why string, waived func(rule string) (string, bool)) []model.GateFinding {
	tools := make([]string, 0, len(inPlay))
	for _, b := range inPlay {
		tools = append(tools, b.Tool)
	}
	var out []model.GateFinding
	for _, id := range mustHeldBy(book, inPlay, tools, waived) {
		out = append(out, ruleFinding(string(id), gateFinding(model.GateNotJudged, string(id), "", 0,
			string(id)+" is not judged: "+why, "mend what this names, then run the check again")))
	}
	return out
}
