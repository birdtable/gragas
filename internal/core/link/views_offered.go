package link

import "slices"

// An OfferedView is a view gragas query offers: its name, and one sentence of
// what it holds.
type OfferedView struct{ Name, Holds string }

// Offered are the views gragas query offers, the one list of them.
func Offered() []OfferedView {
	return slices.Concat([]OfferedView{
		{"rule_standing", "each rule with its status, its strength, its standing and its marks"},
		{"rules_in_force", "the rules a check holds, those active or on trial, each with its strength"},
		{"tag_levels", "each tag, whether it is judged for a file or for a package, and the field a scope counts it in"},
		{"tag_closure", "each tag with every tag it implies, directly or through another"},
		{"rule_file_groups", "each rule in force that holds of files, with its part, its file tags and the patterns the rule files and the review file put it under"},
	}, offeredRules("", "rules in force"),
		offeredRules("proposed_", "proposed rules, which no check holds"))
}

// offeredRules are the three views ruleViews writes with prefix, whose rules
// are what of says.
func offeredRules(prefix, of string) []OfferedView {
	return []OfferedView{
		{prefix + "rule_packages", "each rule with each package it applies to, among the " + of},
		{prefix + "file_rules", "each file with each rule that applies to it and the scope that held, among the " + of},
		{prefix + "package_rules", "each package with each rule that applies to it, among the " + of},
	}
}

// OfferedViews are the names of Offered, in its order.
func OfferedViews() []string {
	offered := Offered()
	names := make([]string, len(offered))
	for i, v := range offered {
		names[i] = v.Name
	}
	return names
}
