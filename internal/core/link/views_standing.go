package link

import "github.com/birdtable/gragas/internal/port"

// StandingDefinitions returns the views of a rule's standing, the one home of
// the decision, in the order each may read the ones before it. rule_standing
// gives each rule its status and strength, its standing and its four marks
// (spec 17.2 and 17.3). A proposed or retired rule stands as its status and has
// no mark. Of another, a binding at severity off counts for nothing; one below
// rung 6 is blocked when blocked_bindings holds it, and else proven when
// binding_proofs does; one at rung 6 is reviewed when its pair stands. A proven
// binding holds its rule, but none of an active must at severity warning or info. The
// rule is enforced by a binding that holds it, else reviewed by a reviewed one,
// else advisory when it is a may and planned when not. It is unproven when a
// binding that counts is none of blocked, proven and reviewed, and it warns when
// it has a proven binding and none that holds it. rules_in_force is the
// rules that are active or on trial, by their status alone, and gives their
// rule_id and strength but no standing; the views of what applies read it, so a
// proposed or retired rule is in none of them.
func StandingDefinitions() []port.Definition {
	return []port.Definition{
		{Name: "rule_standing", Query: `SELECT r.rule_id, r.status, r.strength,
  CASE WHEN r.status IN ('proposed', 'retired') THEN r.status
       WHEN count(*) FILTER (WHERE h.is_proven
         AND (NOT h.is_weak OR r.status <> 'active' OR r.strength <> 'must')) > 0 THEN 'enforced'
       WHEN count(*) FILTER (WHERE h.is_reviewed) > 0 THEN 'reviewed'
       WHEN r.strength = 'may' THEN 'advisory'
       ELSE 'planned' END AS standing,
  r.status = 'trial' AS is_trial,
  r.status IN ('active', 'trial') AND count(*) FILTER (WHERE h.is_blocked) > 0 AS is_blocked,
  r.status IN ('active', 'trial') AND count(*) FILTER (WHERE h.is_unproven) > 0 AS is_unproven,
  r.status = 'active' AND r.strength = 'must' AND count(*) FILTER (WHERE h.is_proven) > 0
    AND count(*) FILTER (WHERE h.is_proven AND NOT h.is_weak) = 0 AS is_warns
FROM rules r LEFT JOIN (
  SELECT b.rule_id,
    b.severity IN ('warning', 'info') AS is_weak,
    b.severity <> 'off' AND b.rung < 6 AND k.n IS NOT NULL AS is_blocked,
    b.severity <> 'off' AND b.rung < 6 AND k.n IS NULL AND p.n IS NOT NULL AS is_proven,
    b.severity <> 'off' AND b.rung = 6 AND e.number IS NOT NULL AS is_reviewed,
    b.severity <> 'off' AND CASE WHEN b.rung = 6 THEN e.number IS NULL ELSE k.n IS NULL AND p.n IS NULL END AS is_unproven
  FROM bindings b
  LEFT JOIN blocked_bindings k ON k.rule_id = b.rule_id AND k.n = b.n
  LEFT JOIN binding_proofs p ON p.rule_id = b.rule_id AND p.n = b.n
  LEFT JOIN example_pairs e ON e.rule_id = b.rule_id AND e.number = b.pair
) h USING (rule_id)
GROUP BY r.rule_id, r.status, r.strength`},
		{Name: "rules_in_force", Query: `SELECT rule_id, strength FROM rules WHERE status IN ('active', 'trial')`},
	}
}

// Definitions returns every view of the link context, standing first.
func Definitions() []port.Definition {
	return append(StandingDefinitions(), AppliesDefinitions()...)
}
