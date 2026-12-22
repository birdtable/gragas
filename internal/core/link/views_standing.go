package link

import "github.com/birdtable/gragas/internal/port"

// StandingDefinitions returns the views of a rule's standing, the one home of
// the decision, in the order each may read the ones before it. rule_standing
// gives each rule its status and strength and what its bindings make of it:
// enforced when a binding is not off, off when every binding is, and
// unenforced when it has none. rules_in_force is the rules that are active or
// on trial, by their status alone, and gives their rule_id and strength but no
// standing; the views of what applies read it, so a proposed or retired rule is
// in none of them.
func StandingDefinitions() []port.Definition {
	return []port.Definition{
		{Name: "rule_standing", Query: `SELECT r.rule_id, r.status, r.strength,
  CASE WHEN count(b.n) = 0 THEN 'unenforced'
       WHEN count(b.n) FILTER (WHERE b.severity <> 'off') > 0 THEN 'enforced'
       ELSE 'off' END AS standing
FROM rules r LEFT JOIN bindings b USING (rule_id)
GROUP BY r.rule_id, r.status, r.strength`},
		{Name: "rules_in_force", Query: `SELECT rule_id, strength FROM rules WHERE status IN ('active', 'trial')`},
	}
}

// Definitions returns every view of the link context, standing first.
func Definitions() []port.Definition {
	return append(StandingDefinitions(), AppliesDefinitions()...)
}
