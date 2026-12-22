package link

import "github.com/birdtable/gragas/internal/port"

// The views that answer which rules apply. The level of a tag comes from the
// evidence of its matchers: a tag a path matcher gives is per file, any other
// is per package. A scope with at least one per-file tag is judged for each
// file and lands in file_rules; any other is judged for each package and lands
// in package_rules. A scope holds when every required tag is in the context and
// no excluded tag is; a rule applies through one of its scopes unless the scope
// of one of its exemptions holds there. tag_closure is what a tag implies.
//
// The tables they read are the contract context's, but for four: files,
// file_tags, packages and package_tags are the project context's facts, which
// the project is read into and the rulebook does not publish.

// AppliesDefinitions returns the evaluation views as the named SELECTs the
// store keeps over the tables, in the order each may read the ones before it.
// file_rules lays the exemptions beside the rules and drops both by a window over
// a path and a rule: DuckDB hands a query's path into a window's partition and
// not into a NOT EXISTS, which would work out the scopes of every file.
func AppliesDefinitions() []port.Definition {
	return []port.Definition{
		{Name: "tag_levels", Query: `SELECT t.tag_id, coalesce(bool_or(m.matcher_kind = 'path'), false) AS is_file
FROM tags t LEFT JOIN tag_matchers m USING (tag_id) GROUP BY t.tag_id`},
		{Name: "tag_closure", Query: `WITH RECURSIVE c (tag_id, implied_tag_id) AS (
  SELECT tag_id, related_tag_id FROM tag_relations WHERE relation = 'implies'
  UNION SELECT c.tag_id, r.related_tag_id FROM c JOIN tag_relations r ON r.tag_id = c.implied_tag_id AND r.relation = 'implies')
SELECT * FROM c`},
		{Name: "scope_needs", Query: `SELECT st.scope_id, count(*) FILTER (WHERE NOT st.is_excluded) AS required_count, bool_or(l.is_file) AS is_file
FROM scope_tags st JOIN tag_levels l USING (tag_id) GROUP BY st.scope_id`},
		{Name: "file_context", Query: `SELECT path, tag_id FROM file_tags
UNION SELECT f.path, p.tag_id FROM files f JOIN package_tags p USING (package_id)`},
		{Name: "file_scopes", Query: `SELECT c.path, st.scope_id
FROM scope_tags st JOIN file_context c USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE n.is_file
GROUP BY c.path, st.scope_id, n.required_count
HAVING count(*) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded) = 0`},
		{Name: "package_scopes", Query: `SELECT p.package_id, st.scope_id
FROM scope_tags st JOIN package_tags p USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE NOT n.is_file
GROUP BY p.package_id, st.scope_id, n.required_count
HAVING count(*) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded) = 0`},
		{Name: "file_rules", Query: `SELECT path, rule_id, scope_id
FROM (SELECT path, rule_id, scope_id, bool_or(is_exemption) OVER (PARTITION BY path, rule_id) AS is_exempt FROM (
  SELECT fs.path, rs.rule_id, fs.scope_id, false AS is_exemption FROM file_scopes fs JOIN rule_scopes rs USING (scope_id)
  UNION ALL SELECT fs.path, e.rule_id, fs.scope_id, true FROM file_scopes fs JOIN exemptions e USING (scope_id)
  UNION ALL SELECT f.path, e.rule_id, ps.scope_id, true FROM package_scopes ps JOIN exemptions e USING (scope_id) JOIN files f USING (package_id)))
WHERE NOT is_exempt`},
		{Name: "package_rules", Query: `SELECT ps.package_id, rs.rule_id, ps.scope_id
FROM package_scopes ps JOIN rule_scopes rs USING (scope_id)
WHERE NOT EXISTS (SELECT 1 FROM exemptions e JOIN package_scopes x ON x.scope_id = e.scope_id AND x.package_id = ps.package_id WHERE e.rule_id = rs.rule_id)`},
	}
}
