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
		// A rule with a path glob starts from the files its globs match, and one
		// with none from its package's files. Every file of a package joined
		// with every rule of it, to be filtered after, is a product the engine
		// holds, and a large rulebook's is past the memory a query may take.
		// The second half takes m.path, so that a filter on the path reaches the
		// matches. It reads the globs by their number for each rule: two globs
		// of one rule may match one file, which holds the rule once.
		{Name: prefix + "file_rules", Query: `SELECT h.path, h.rule_id, h.scope_id FROM (
  SELECT f.path, p.package_id, p.rule_id, p.scope_id
  FROM files f JOIN (SELECT * FROM ` + prefix + `package_rules q WHERE NOT EXISTS
      (SELECT 1 FROM rule_globs g WHERE g.package_id = q.package_id AND g.rule_id = q.rule_id AND NOT g.is_exemption)) p USING (package_id)
  UNION ALL
  SELECT m.path, p.package_id, p.rule_id, p.scope_id
  FROM (` + globMatches("n.globs = 1", "") + `
    UNION ALL ` + globMatches("n.globs > 1", "DISTINCT ") + `) m
  JOIN ` + prefix + `package_rules p USING (package_id, rule_id) JOIN files f USING (path, package_id)) h
WHERE NOT EXISTS (SELECT 1 FROM rule_globs g JOIN glob_files m USING (pattern) WHERE g.package_id = h.package_id AND g.rule_id = h.rule_id AND g.is_exemption AND m.path = h.path)`},
	}
}

// globMatches is each file a rule's path globs match, for the rules whose
// number of them, n.globs, is as which says.
func globMatches(which, distinct string) string {
	return `SELECT ` + distinct + `g.package_id, g.rule_id, m.path FROM rule_globs g
    JOIN (SELECT package_id, rule_id, count(*) AS globs FROM rule_globs WHERE NOT is_exemption GROUP BY package_id, rule_id) n USING (package_id, rule_id)
    JOIN glob_files m USING (pattern) WHERE NOT g.is_exemption AND ` + which
}
