package contract

// A bundle's rule maps read into the model's types, for a switch's plan
// (S28). It only copies, row by row, and decides nothing: each field of a
// map is display only in the contract, and an optional one is handed to
// textOf, never branched on here.

import (
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// RuleMapsOf is the rule maps a bundle publishes, one toward each rulebook
// it maps, in the bundle's order, each row as the bundle writes it.
func RuleMapsOf(doc mc.BundleDocument) []model.BundleRuleMap {
	return mapped(doc.RuleMap, ruleMapRead)
}

func ruleMapRead(m mc.RuleMap) model.BundleRuleMap {
	return model.BundleRuleMap{Toward: string(m.Rulebook), Rows: mapped(m.Rows, ruleMapRowRead)}
}

func ruleMapRowRead(r mc.RuleMapRows) model.RuleMapRow {
	return model.RuleMapRow{Left: model.RuleID(textOf(r.Left)), Arrived: model.RuleID(textOf(r.Arrived)), Mark: model.MapMark(r.Mark), Reason: textOf(r.Reason)}
}
