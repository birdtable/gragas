package coreapi

import (
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// ruleByDigest puts on each finding of a file held by its digest the rule that
// binds the finding's key, where one does. found are the findings of the
// installed, the placed and the agent files. A stale rendering is of no key:
// no file differs from what was written.
func ruleByDigest(found []model.GateFinding, rules map[string]string) {
	for i, f := range found {
		key := ""
		switch _, placed := project.PlacedIn(f.File); {
		case f.Kind == model.GatePlacedOutOfDate, f.Kind == model.GateInstalledFileDiffers && placed:
			key = audit.KeyPlaced
		case f.Kind == model.GateInstalledFileDiffers, f.Kind == model.GateRenderingEdited, f.Kind == model.GateRenderingMissing:
			key = audit.KeyInstalled
		}
		if key != "" {
			found[i].Rule = model.RuleID(rules[key])
		}
	}
}

// ruleBaselines puts on the baseline findings and rows the rule that binds the
// baselines key, where one does. must is whether a must rule does: a baseline
// with no ticket fails only then, and a row is then counted as not judged.
func ruleBaselines(found []model.GateFinding, rows []model.NotChecked, rule string, must bool) {
	for i, f := range found {
		found[i].Rule = model.RuleID(rule)
		if f.Kind == model.GateBaselineNoTicket && !must {
			found[i].Advisory = true
		}
	}
	if rule == "" {
		return
	}
	for i, r := range rows {
		rows[i] = model.NotChecked{Msg: audit.Unjudged(audit.KeyBaselines, r.Msg).String(), Counted: must}
	}
}
