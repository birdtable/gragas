package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/port"
)

// OneRuleAKey is the check of a load that a key gragas computes is the check of
// one rule: check reports under one rule id a key, so a second rule's binding
// would replace the first without a word. Many rules bind the layout, by design.
func OneRuleAKey() port.TableCheck {
	keys := slices.DeleteFunc(audit.ComputedKeys(), func(k string) bool { return k == audit.KeyLayout })
	bound := `FROM bindings b JOIN rules r ON r.rule_id = b.rule_id
WHERE b.tool_id = '` + audit.Program + `' AND b.rung = 0 AND r.status IN ('active', 'trial')
  AND b.entry IN ('` + strings.Join(keys, "', '") + `')`
	return port.TableCheck{
		Name:    "two rules are not checked by one key of " + audit.Program,
		Comment: "check reports a key's findings under one rule, so of two rules on it the first is lost.",
		// one row a rule, so each is found on its own line
		Query: `SELECT DISTINCT b.rule_id, b.entry ` + bound + `
  AND b.entry IN (SELECT b.entry ` + bound + `
    GROUP BY b.entry HAVING count(DISTINCT b.rule_id) > 1)
ORDER BY b.entry, b.rule_id;`,
	}
}
