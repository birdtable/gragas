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
			Name:    "a rulebook extends at most one rulebook",
			Comment: "A rulebook has one parent; a second row would leave two to read the rules from.",
			Query:   `SELECT other_rulebook FROM rulebook_extends WHERE (SELECT COUNT(*) FROM rulebook_extends) > 1 ORDER BY other_rulebook;`,
		},
		{
			Name:    "an exemption cites a source once without a place",
			Comment: "The same as for a rule: a copy of one reference with no location is refused, since UNIQUE lets NULLs repeat.",
			Query: `SELECT rule_id, scope_id, source_id FROM exemption_sources WHERE location IS NULL ` +
				`GROUP BY rule_id, scope_id, source_id HAVING COUNT(*) > 1 ORDER BY rule_id, scope_id, source_id;`,
		},
		{
			Name:    "a binding sets every option it requires",
			Comment: "A binding's options column holds the values and binding_options what they may be; a required option the binding leaves out, or sets to null, is a binding the tool cannot be configured from.",
			Query: `SELECT o.rule_id, o.n, o.name FROM binding_options AS o ` +
				`JOIN bindings AS b ON b.rule_id = o.rule_id AND b.n = o.n ` +
				`WHERE o.is_required AND (b.options IS NULL OR json_extract_string(b.options, '$."' || o.name || '"') IS NULL) ` +
				`ORDER BY o.rule_id, o.n, o.name;`,
		},
		{
			Name:    "a binding sets only the options it declares",
			Comment: "A binding's options column may name only the options binding_options declares for that binding, so a misspelt or invented option is refused and not passed to the tool.",
			Query: `SELECT b.rule_id, b.n, k.name FROM bindings AS b, unnest(json_keys(b.options)) AS k(name) ` +
				`WHERE b.options IS NOT NULL AND NOT EXISTS (SELECT 1 FROM binding_options AS o ` +
				`WHERE o.rule_id = b.rule_id AND o.n = b.n AND o.name = k.name) ORDER BY b.rule_id, b.n, k.name;`,
		},
	}
}
