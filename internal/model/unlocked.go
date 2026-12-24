package model

// RulesLeft are rules that nothing in a project checks, and why.
type RulesLeft struct {
	Rules     []RuleID `json:"rules"`
	MustRules []RuleID `json:"must_rules,omitempty"`
	// OtherParts says no tool of them is for the project's parts, which is no
	// gap; without it the release holds no plugin for the tool yet.
	OtherParts bool `json:"other_parts,omitempty"`
}

// Left is how many rules the rows of p leave unchecked for the one reason,
// otherParts, and how many of those are a must. A rule of two such tools is
// counted once, and the two reasons are never summed.
func (p ProjectCheck) Left(otherParts bool) (rules, must int) {
	all, musts := map[RuleID]bool{}, map[RuleID]bool{}
	for _, n := range p.NotChecked {
		if n.Left == nil || n.Left.OtherParts != otherParts {
			continue
		}
		for _, id := range n.Left.Rules {
			all[id] = true
		}
		for _, id := range n.Left.MustRules {
			musts[id] = true
		}
	}
	return len(all), len(musts)
}
