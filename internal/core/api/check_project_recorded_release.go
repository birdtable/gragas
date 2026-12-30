package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// stillRead is a row of the merge base as its rule reads it in the release the pin names, and whether a recorded run
// shows the rule there at all. What the release took is a line each. A rulebook that is a folder of the repository took
// nothing, and a judge that is not known reads every name.
func (c *recordedCheck) stillRead(l project.Loaded, w model.HeldCheck, rules baseRules) (model.HeldCheck, bool) {
	if w.Recorded == nil || !released(l) {
		return w, true
	}
	if !shownByRun(w.Rule, rules) {
		c.lineOnce("the recorded run of " + c.text(w.Rule) + " is no longer asked: no recorded run shows that rule in this release")
		return w, false
	}
	uses, known := judgedNames(w.Rule, rules)
	if !known {
		return w, true
	}
	asked := *w.Recorded
	for _, name := range unusedNames(w.Recorded, uses) {
		c.lineOnce("recorded." + name + " of " + c.text(w.Rule) + " is no longer asked: the rule does not read it in this release")
		switch name {
		case "days_old":
			asked.DaysOld = 0
		case "design":
			asked.Design = ""
		case "factors":
			asked.Factors = nil
		case "floors":
			asked.Floors = nil
		case "forbidden":
			asked.Forbidden = ""
		case "folder":
			asked.Folder = ""
		case "longest_wait_millis":
			asked.LongestWaitMillis = 0
		case "migrations":
			asked.Migrations = nil
		case "minimums":
			asked.Minimums = nil
		case "private":
			asked.Private = ""
		case "queries":
			asked.Queries = nil
		case "request_budgets":
			asked.RequestBudgets = nil
		case "shared":
			asked.Shared = ""
		case "source":
			asked.Source = ""
		case "workload":
			asked.Workload = ""
		}
	}
	w.Recorded = &asked
	return w, true
}

// judgedNames is each name of a row that a judge of the rule reads, and whether every one of its judges is known.
func judgedNames(id string, rules baseRules) ([]string, bool) {
	var uses []string
	for _, r := range rules.book.Rules {
		if string(r.ID) != id {
			continue
		}
		for _, b := range r.Bindings {
			if !recordedBinding(b) {
				continue
			}
			judge, named := b.Value.(string)
			reads, known := proof.RecordedUses(judge)
			if !named || !known {
				return nil, false
			}
			uses = append(uses, reads...)
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(uses))), true
}
