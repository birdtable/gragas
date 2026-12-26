package link

import (
	"slices"

	"github.com/birdtable/gragas/internal/port"
)

// The views that answer which rules apply. They decide nothing: rule_answers
// holds what project.Scope.Applies, which check asks, said of each rule in
// each package, and rule_globs and glob_files the files such a rule judges. A
// rule is in the views only when rules_in_force holds it; the proposed_ views
// give the proposed rules in the same way, apart. tag_closure is what a tag
// implies.
//
// The tables they read are the contract context's, but for those the project
// is read into, which the rulebook does not publish.

// AppliesDefinitions returns the evaluation views as the named SELECTs the
// store keeps over the tables, in the order each may read the ones before it.
// scope_id is the rule's scope, null for a rule with none.
func AppliesDefinitions() []port.Definition {
	return slices.Concat([]port.Definition{
		{Name: "tag_levels", Query: `SELECT t.tag_id, coalesce(bool_or(m.matcher_kind = 'path'), false) AS is_file,
  CASE WHEN bool_or(m.matcher_kind = 'path') THEN 'path' ELSE t.dimension_id END AS field
FROM tags t LEFT JOIN tag_matchers m USING (tag_id) GROUP BY t.tag_id, t.dimension_id`},
		{Name: "tag_closure", Query: `WITH RECURSIVE c (tag_id, implied_tag_id) AS (
  SELECT tag_id, related_tag_id FROM tag_relations WHERE relation = 'implies'
  UNION SELECT c.tag_id, r.related_tag_id FROM c JOIN tag_relations r ON r.tag_id = c.implied_tag_id AND r.relation = 'implies')
SELECT * FROM c`},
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
		{Name: prefix + "package_rules", Query: `SELECT a.package_id, a.rule_id, s.scope_id
FROM rule_answers a JOIN ` + from + ` r USING (rule_id) LEFT JOIN rule_scopes s USING (rule_id)
WHERE a.verdict = 'applies'`},
		{Name: prefix + "file_rules", Query: `SELECT f.path, p.rule_id, p.scope_id
FROM files f JOIN ` + prefix + `package_rules p USING (package_id)
WHERE (NOT EXISTS (SELECT 1 FROM rule_globs g WHERE g.package_id = p.package_id AND g.rule_id = p.rule_id AND NOT g.is_exemption)
    OR EXISTS (SELECT 1 FROM rule_globs g JOIN glob_files m USING (pattern) WHERE g.package_id = p.package_id AND g.rule_id = p.rule_id AND NOT g.is_exemption AND m.path = f.path))
  AND NOT EXISTS (SELECT 1 FROM rule_globs g JOIN glob_files m USING (pattern) WHERE g.package_id = p.package_id AND g.rule_id = p.rule_id AND g.is_exemption AND m.path = f.path)`},
	}
}
