package contract

import "github.com/birdtable/gragas/internal/port"

// referenceChecks are the names a rulebook's rows write that must be there.
// The store is given no foreign key and a load runs only its checks, so a name
// with a key in the tables' declarations needs a check here too.
func referenceChecks() []port.TableCheck {
	return []port.TableCheck{
		{
			Name:    "a rule relates only to rules that exist",
			Comment: "A relation to no rule says nothing.",
			Query: `SELECT l.rule_id, l.related_rule_id FROM rule_relations AS l ` +
				`WHERE NOT EXISTS (SELECT 1 FROM rules AS r WHERE r.rule_id = l.related_rule_id) ORDER BY l.rule_id, l.related_rule_id;`,
		},
		{
			Name:    "a rule is replaced only by a rule that exists",
			Comment: "A reader of the retired rule is sent to its replacement.",
			Query: `SELECT o.rule_id FROM rules AS o WHERE o.replaced_by_rule_id IS NOT NULL ` +
				`AND NOT EXISTS (SELECT 1 FROM rules AS r WHERE r.rule_id = o.replaced_by_rule_id) ORDER BY o.rule_id;`,
		},
		{
			Name:    "a rule cites only sources that exist",
			Comment: "A citation of no source backs nothing.",
			Query: `SELECT c.rule_id, c.n FROM rule_sources AS c ` +
				`WHERE NOT EXISTS (SELECT 1 FROM sources AS s WHERE s.source_id = c.source_id) ORDER BY c.rule_id, c.n;`,
		},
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
