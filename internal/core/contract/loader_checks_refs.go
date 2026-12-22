package contract

import "github.com/birdtable/gragas/internal/port"

// referenceChecks are the names a row writes that no key of the tables holds:
// a list's entries, a column with no key, and a decision a source's locator
// names. A name with a key is refused by the key's own query (References).
func referenceChecks() []port.TableCheck {
	return []port.TableCheck{
		{
			Name:    "a decision cites only rules that exist",
			Comment: "cited_rules is a list, which no key holds.",
			Query: `SELECT DISTINCT d.decision_id FROM (SELECT decision_id, unnest(cited_rules) AS cited FROM decisions) AS d ` +
				`WHERE NOT EXISTS (SELECT 1 FROM rules AS r WHERE r.rule_id = d.cited) ORDER BY d.decision_id;`,
		},
		{
			Name:    "a rule's reasoning names a decision that exists",
			Comment: "The column has no key.",
			Query: `SELECT g.rule_id FROM rule_reasoning AS g WHERE g.decision IS NOT NULL ` +
				`AND NOT EXISTS (SELECT 1 FROM decisions AS d WHERE d.decision_id = g.decision) ORDER BY g.rule_id;`,
		},
		{
			Name: "an own decision a rule cites names a decision that exists",
			Comment: "The locator of an own-decision source is a decision's id, with or without decision: before it. " +
				"One with a slash or a second colon points outside the rulebook.",
			Query: `SELECT c.rule_id, c.n FROM rule_sources AS c JOIN sources AS s ON s.source_id = c.source_id ` +
				`WHERE s.kind = 'own-decision' AND regexp_full_match(regexp_replace(s.locator, '^decision:', ''), '[^:/]+') ` +
				`AND NOT EXISTS (SELECT 1 FROM decisions AS d WHERE d.decision_id = regexp_replace(s.locator, '^decision:', '')) ` +
				`ORDER BY c.rule_id, c.n;`,
		},
	}
}
