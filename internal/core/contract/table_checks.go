package contract

import "github.com/birdtable/gragas/internal/port"

// TableChecks are every rule of the tables that reads more than one table.
func TableChecks() []port.TableCheck {
	return []port.TableCheck{
		{
			Name:    "a scope requires at least one tag",
			Comment: "A scope that only excludes tags holds for every file and package, so no rule scoped by it could be told from a rule with no scope.",
			Query: `SELECT s.scope_id FROM scopes AS s ` +
				`WHERE NOT EXISTS (SELECT 1 FROM scope_tags AS st WHERE st.scope_id = s.scope_id AND NOT st.is_excluded) ` +
				`ORDER BY s.scope_id;`,
		},
		{
			Name:    "a dimension that refuses is one a project can declare",
			Comment: "A dimension whose missing tag refuses the answer must be one a project can declare a tag of, or no project could ever be answered. A pin takes a part or a kind by its tag alone; a tag of any other dimension needs a declared matcher.",
			Query: `SELECT d.dimension_id FROM dimensions AS d ` +
				`WHERE d.when_missing = 'refuse' AND NOT EXISTS (` +
				`SELECT 1 FROM tags AS t WHERE t.dimension_id = d.dimension_id AND (d.dimension_id IN ('part', 'kind') OR EXISTS (` +
				`SELECT 1 FROM tag_matchers AS m WHERE m.tag_id = t.tag_id AND m.matcher_kind = 'declared'))) ` +
				`ORDER BY d.dimension_id;`,
		},
		{
			Name:    "a rule cites a source once without a place",
			Comment: "UNIQUE lets NULLs repeat, so two references to one source with the same backs and no location would both load; with a place they are two references, without one they are a copy.",
			Query: `SELECT rule_id, source_id, backs FROM rule_sources WHERE location IS NULL ` +
				`GROUP BY rule_id, source_id, backs HAVING COUNT(*) > 1 ORDER BY rule_id, source_id, backs;`,
		},
		{
			Name:    "a binding's no_tool stands at rung 6 alone",
			Comment: "Why no tool can judge a rule is what a review binding says; a binding of a tool that says it denies itself.",
			Query:   `SELECT rule_id, n FROM bindings WHERE no_tool IS NOT NULL AND rung <> 6 ORDER BY rule_id, n;`,
		},
		{
			Name:    "a rule with no_tool has no tool's check that is not off",
			Comment: "A rule a tool checks is one a tool can judge.",
			Query: `SELECT r.rule_id, r.n FROM bindings AS r WHERE r.no_tool IS NOT NULL ` +
				`AND EXISTS (SELECT 1 FROM bindings AS t WHERE t.rule_id = r.rule_id AND t.rung < 6 AND t.severity <> 'off') ` +
				`ORDER BY r.rule_id, r.n;`,
		},
		{
			Name:    "a rulebook that lists the layers below it names a base",
			Comment: "The layers are those of a base.",
			Query:   `SELECT other_rulebook FROM rulebook_bases WHERE NOT EXISTS (SELECT 1 FROM rulebook_base) ORDER BY other_rulebook;`,
		},
		{
			Name:    "a rulebook is no layer below itself",
			Comment: "A chain of bases that comes back to a rulebook has no bottom.",
			Query:   `SELECT b.other_rulebook FROM rulebook_bases b JOIN rulebook r ON r.name = b.other_rulebook UNION SELECT b.other_rulebook FROM rulebook_base b JOIN rulebook r ON r.name = b.other_rulebook ORDER BY 1;`,
		},
		{
			Name:    "a rulebook stands on at most seven layers",
			Comment: "Each layer's rules, plugins and owners are read by every one above it.",
			Query:   `SELECT count(*) AS layers FROM rulebook_bases HAVING count(*) > 7;`,
		},
		{
			Name:    "an exemption cites a source once without a place",
			Comment: "The same as for a rule: a copy of one reference with no location is refused, since UNIQUE lets NULLs repeat.",
			Query: `SELECT rule_id, scope_id, source_id FROM exemption_sources WHERE location IS NULL ` +
				`GROUP BY rule_id, scope_id, source_id HAVING COUNT(*) > 1 ORDER BY rule_id, scope_id, source_id;`,
		},
	}
}
