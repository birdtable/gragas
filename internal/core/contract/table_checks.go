package contract

// A TableCheck is a rule of the tables that a CHECK cannot hold, because it
// reads a row of another table. It has the shape of ddl.Reference: a name, a
// comment and a SELECT that returns the offending rows, none when the rule
// holds, so adopting go-sql's own check later is a change of type. The store
// adapter runs each at load and refuses on any row.
type TableCheck struct {
	Name    string // what the rule is, as a short phrase
	Comment string // why the rule holds
	Query   string // the rows that break it, each the id of the one that does
}

// TableChecks are every rule of the tables that reads more than one table.
func TableChecks() []TableCheck {
	return []TableCheck{
		{
			Name:    "a scope requires at least one tag",
			Comment: "A scope that only excludes tags holds for every file and package, so no rule scoped by it could be told from a rule with no scope (D33).",
			Query: `SELECT s.scope_id FROM scopes AS s ` +
				`WHERE NOT EXISTS (SELECT 1 FROM scope_tags AS st WHERE st.scope_id = s.scope_id AND NOT st.is_excluded) ` +
				`ORDER BY s.scope_id;`,
		},
		{
			Name:    "a dimension that refuses has a declared matcher",
			Comment: "A dimension whose missing tag refuses the answer must be one a project can declare a tag of, or no project could ever be answered.",
			Query: `SELECT d.dimension_id FROM dimensions AS d ` +
				`WHERE d.when_missing = 'refuse' AND NOT EXISTS (` +
				`SELECT 1 FROM tag_matchers AS m JOIN tags AS t ON t.tag_id = m.tag_id ` +
				`WHERE t.dimension_id = d.dimension_id AND m.matcher_kind = 'declared') ` +
				`ORDER BY d.dimension_id;`,
		},
	}
}
