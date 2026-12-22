package link

import (
	"slices"

	"github.com/birdtable/gragas/internal/port"
)

// The views that answer which rules apply, as check says it of a folder
// (project.Scope.Applies). A rule is in them only when rules_in_force holds
// it; the proposed_ views give the proposed rules in the same way, apart. A
// rule applies only where its own part, the first word of its id, is a tag of
// the package. A scope holds when one required tag
// of each of its fields is in the context and no excluded tag is: the tags a
// path matcher gives are one field, whatever their dimension, and any other
// tag's field is its dimension. A rule with no scope applies wherever its own
// part is. A package that declares no kind is held by a rule's scope by kind,
// and no exemption by kind lifts a rule there: the contexts give it every kind
// as not declared, and a scope says whether it holds by declared tags alone.
//
// Check judges a folder and file_rules a file, so a scope by a glob that
// matches files only, such as **/*.go, holds in the view and never in check. An
// exemption by path goes by folder in both, so the views never lift more than
// check does: its globs are matched against the folder of the package, which
// the facts hold as package_tags rows of a path matcher, and no file's own tag
// lifts a rule.
//
// The level of a tag comes from the evidence of its matchers: a tag a path
// matcher gives is per file, any other is per package. A scope with at least one
// per-file tag is judged for each file and lands in file_rules; any other is
// judged for each package and lands in package_rules; a rule with no scope is
// in file_rules, its scope_id null. A rule applies unless the scope of one of
// its exemptions holds there. tag_closure is what a tag implies.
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
	return slices.Concat([]port.Definition{
		{Name: "tag_levels", Query: `SELECT t.tag_id, coalesce(bool_or(m.matcher_kind = 'path'), false) AS is_file,
  CASE WHEN bool_or(m.matcher_kind = 'path') THEN 'path' ELSE t.dimension_id END AS field
FROM tags t LEFT JOIN tag_matchers m USING (tag_id) GROUP BY t.tag_id, t.dimension_id`},
		{Name: "tag_closure", Query: `WITH RECURSIVE c (tag_id, implied_tag_id) AS (
  SELECT tag_id, related_tag_id FROM tag_relations WHERE relation = 'implies'
  UNION SELECT c.tag_id, r.related_tag_id FROM c JOIN tag_relations r ON r.tag_id = c.implied_tag_id AND r.relation = 'implies')
SELECT * FROM c`},
		{Name: "scope_needs", Query: `SELECT st.scope_id, count(DISTINCT l.field) FILTER (WHERE NOT st.is_excluded) AS required_count, bool_or(l.is_file) AS is_file
FROM scope_tags st JOIN tag_levels l USING (tag_id) GROUP BY st.scope_id`},
		{Name: "package_context", Query: `SELECT t.package_id, t.tag_id, true AS is_declared, coalesce(m.matcher_kind = 'path', false) AS is_folder
FROM package_tags t LEFT JOIN tag_matchers m ON m.matcher_id = t.matcher_id
UNION ALL SELECT p.package_id, k.tag_id, false, false FROM packages p CROSS JOIN tag_levels k
WHERE k.field = 'kind' AND NOT EXISTS (SELECT 1 FROM package_tags t JOIN tag_levels l USING (tag_id) WHERE t.package_id = p.package_id AND l.field = 'kind')`},
		{Name: "file_context", Query: `SELECT path, tag_id, true AS is_declared FROM file_tags
UNION SELECT f.path, c.tag_id, c.is_declared FROM files f JOIN package_context c USING (package_id) WHERE NOT c.is_folder`},
		{Name: "file_scopes", Query: `SELECT c.path, st.scope_id,
  count(DISTINCT l.field) FILTER (WHERE NOT st.is_excluded AND c.is_declared) = n.required_count AS is_declared
FROM scope_tags st JOIN file_context c USING (tag_id) JOIN tag_levels l USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE n.is_file
GROUP BY c.path, st.scope_id, n.required_count
HAVING count(DISTINCT l.field) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded AND c.is_declared) = 0`},
		{Name: "package_scopes", Query: `SELECT p.package_id, st.scope_id,
  count(DISTINCT l.field) FILTER (WHERE NOT st.is_excluded AND p.is_declared) = n.required_count AS is_declared
FROM scope_tags st JOIN package_context p USING (tag_id) JOIN tag_levels l USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE NOT n.is_file
GROUP BY p.package_id, st.scope_id, n.required_count
HAVING count(DISTINCT l.field) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded AND p.is_declared) = 0`},
		{Name: "exemption_scopes", Query: `SELECT p.package_id, st.scope_id
FROM scope_tags st JOIN package_context p USING (tag_id) JOIN tag_levels l USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE p.is_declared AND (l.field <> 'path' OR p.is_folder)
GROUP BY p.package_id, st.scope_id, n.required_count
HAVING count(DISTINCT l.field) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded) = 0`},
	}, ruleViews("", "rules_in_force"),
		ruleViews("proposed_", "(SELECT rule_id FROM rules WHERE status = 'proposed')"))
}

// ruleViews are the views of where the rules that from gives apply, each name
// begun with prefix. What is in force and what is only proposed are read by one
// logic, and no view of one holds a rule of the other.
func ruleViews(prefix, from string) []port.Definition {
	return []port.Definition{
		{Name: prefix + "rule_packages", Query: `SELECT p.package_id, r.rule_id
FROM ` + from + ` r JOIN package_tags p ON p.tag_id = split_part(r.rule_id, '.', 1) JOIN tag_levels l ON l.tag_id = p.tag_id AND l.field = 'part'`},
		{Name: prefix + "file_rules", Query: `SELECT w.path, w.rule_id, w.scope_id
FROM (SELECT path, rule_id, scope_id, bool_or(is_exemption) OVER (PARTITION BY path, rule_id) AS is_exempt FROM (
  SELECT fs.path, rs.rule_id, fs.scope_id, false AS is_exemption FROM file_scopes fs JOIN rule_scopes rs USING (scope_id)
  UNION ALL SELECT f.path, o.rule_id, CAST(NULL AS VARCHAR), false FROM files f JOIN ` + prefix + `rule_packages o USING (package_id)
    WHERE o.rule_id NOT IN (SELECT rule_id FROM rule_scopes)
  UNION ALL SELECT f.path, e.rule_id, x.scope_id, true FROM exemption_scopes x JOIN exemptions e USING (scope_id) JOIN files f USING (package_id))) w
JOIN files f ON f.path = w.path JOIN ` + prefix + `rule_packages o ON o.package_id = f.package_id AND o.rule_id = w.rule_id
WHERE NOT w.is_exempt`},
		{Name: prefix + "package_rules", Query: `SELECT ps.package_id, rs.rule_id, ps.scope_id
FROM package_scopes ps JOIN rule_scopes rs USING (scope_id) JOIN ` + prefix + `rule_packages o ON o.package_id = ps.package_id AND o.rule_id = rs.rule_id
WHERE NOT EXISTS (SELECT 1 FROM exemptions e JOIN exemption_scopes x ON x.scope_id = e.scope_id AND x.package_id = ps.package_id WHERE e.rule_id = rs.rule_id)`},
	}
}
