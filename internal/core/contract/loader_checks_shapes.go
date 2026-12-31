package contract

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The shapes the YAML schemas of format 3 hold a written value to, each
// matched against the whole value.
const (
	slugForm   = `[a-z0-9]+(-[a-z0-9]+)*`
	partForm   = `[a-z]+`
	ruleIDForm = partForm + `\.` + slugForm + `\.[1-9][0-9]*`
	dateForm   = `[0-9]{4}-[0-9]{2}-[0-9]{2}`
	semverForm = `(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)`
	hashForm   = `t2:[0-9a-f]{64}`
	urlForm    = `https://[^\s]+`
	saysForm   = `\s*\S+(\s+\S+){0,39}\s*`
)

// targets are the kinds of thing a tool is run on.
const targets = `'source', 'config', 'migration', 'container', 'workflow', 'iac', 'api-spec', 'prose', ` +
	`'commit', 'telemetry-registry', 'dependency', 'package'`

// shape is the check that column of table matches form wherever it holds a
// value; key are the columns that name an offending row.
func shape(name, table, column, form, key string) port.TableCheck {
	return port.TableCheck{
		Name:    name,
		Comment: "The schema of the YAML form holds the value to this shape, and the column to less.",
		Query: `SELECT ` + key + ` FROM ` + table + ` WHERE NOT regexp_full_match(` + column + `, '` + form + `') ` +
			`ORDER BY ` + key + `;`,
	}
}

// tagShape is shape for the tags of one dimension, whose id is written as
// prefix and a slug.
func tagShape(name, dimension, form string) port.TableCheck {
	return port.TableCheck{
		Name:    name,
		Comment: "A tag's id is the slug the YAML form writes, after its part's for a concern and the dimension's name for a kind.",
		Query: `SELECT tag_id FROM tags WHERE dimension_id = '` + dimension + `' ` +
			`AND NOT regexp_full_match(tag_id, '` + form + `') ORDER BY tag_id;`,
	}
}

// shapeChecks are the reserved part and the shapes of ids, dates, versions
// and the other written values.
func shapeChecks() []port.TableCheck {
	return []port.TableCheck{
		{
			Name:    "no part is named " + model.EnginePart,
			Comment: "It is the first word of the engine's own check ids, such as " + model.ValidateCheck + ".",
			Query:   `SELECT tag_id FROM tags WHERE dimension_id = 'part' AND tag_id = '` + model.EnginePart + `';`,
		},
		tagShape("a layer's id is a slug", "layer", slugForm),
		tagShape("a part's id is lower-case letters", "part", partForm),
		tagShape("a concern's id is its part, a full stop and a slug", "concern", partForm+`\.`+slugForm),
		{
			Name:    "two decisions of one day stand at different positions",
			Comment: "Decisions of one day are listed by their positions; at one position the order would not be the author's.",
			Query: `SELECT d.decision_id FROM decisions AS d ` +
				`WHERE EXISTS (SELECT 1 FROM decisions AS e ` +
				`WHERE e.decided_on = d.decided_on AND e.position = d.position AND e.decision_id <> d.decision_id) ` +
				`ORDER BY d.decision_id;`,
		},
		{
			Name:    "sibling tags stand at different positions",
			Comment: "Two tags of one dimension that imply the same tag, or imply none, are listed by their positions; at one position the order would not be the author's.",
			Query: `SELECT t.tag_id FROM tags AS t ` +
				`WHERE EXISTS (SELECT 1 FROM tags AS u ` +
				`WHERE u.dimension_id = t.dimension_id AND u.position = t.position AND u.tag_id <> t.tag_id ` +
				`AND (EXISTS (SELECT 1 FROM tag_relations AS a JOIN tag_relations AS b ON b.related_tag_id = a.related_tag_id ` +
				`WHERE a.tag_id = t.tag_id AND b.tag_id = u.tag_id) ` +
				`OR NOT EXISTS (SELECT 1 FROM tag_relations AS r WHERE r.tag_id IN (t.tag_id, u.tag_id)))) ` +
				`ORDER BY t.tag_id;`,
		},
		{
			Name:    "a concern implies one part, the one its id begins with",
			Comment: "A concern is a part's: it stands under one part and no other tag.",
			Query: `SELECT t.tag_id FROM tags AS t LEFT JOIN tag_relations AS r ON r.tag_id = t.tag_id ` +
				`LEFT JOIN tags AS p ON p.tag_id = r.related_tag_id AND p.dimension_id = 'part' ` +
				`AND p.tag_id = split_part(t.tag_id, '.', 1) WHERE t.dimension_id = 'concern' ` +
				`GROUP BY t.tag_id HAVING count(r.related_tag_id) <> 1 OR count(p.tag_id) <> 1 ORDER BY t.tag_id;`,
		},
		tagShape("a kind's id is kind, a full stop and a slug", "kind", `kind[.]`+slugForm),
		shape("a rule's id is part, concern and number", "rules", "rule_id", ruleIDForm, "rule_id"),
		shape("a source's id is a slug", "sources", "source_id", slugForm, "source_id"),
		shape("a decision's id is a slug", "decisions", "decision_id", slugForm, "decision_id"),
		shape("a term's id is a slug", "terms", "term_id", slugForm, "term_id"),
		shape("a tool's id is a slug", "tools", "tool_id", slugForm, "tool_id"),
		{
			Name:    "a tool's part is a part of the vocabulary",
			Comment: "A part nobody can pin would leave the tool's file out of every project.",
			Query: `SELECT t.tool_id, t.part FROM (SELECT tool_id, unnest(parts) AS part FROM tools) AS t ` +
				`LEFT JOIN tags AS g ON g.tag_id = t.part AND g.dimension_id = 'part' WHERE g.tag_id IS NULL ORDER BY t.tool_id, t.part;`,
		},
		shape("a binding's checker is a slug", "bindings", "checker", slugForm, "rule_id, n"),
		{
			Name:    "a binding's owner says what its place is, a file or a folder, one in the repository",
			Comment: "An owner has a what, a place of file or folder and a per of repository; per program is not built.",
			// a what of white space alone says nothing, as the reader reads it
			Query: `SELECT rule_id, n FROM bindings WHERE owner IS NOT NULL AND (regexp_full_match(coalesce(json_extract_string(owner, '$.what'), ''), '[\t\n\v\f\r\x85\p{Z}]*') ` +
				`OR coalesce(json_extract_string(owner, '$.place'), 'file') NOT IN ('file', 'folder') ` +
				`OR coalesce(json_extract_string(owner, '$.per'), 'repository') <> 'repository' ` +
				`OR len(list_filter(json_keys(owner), lambda k: k NOT IN ('what', 'place', 'per'))) > 0) ORDER BY rule_id, n;`,
		},
		shape("a rule's review date is a date", "rules", "review_by", dateForm, "rule_id"),
		shape("a rule's zero-by date is a date", "rules", "zero_by", dateForm, "rule_id"),
		shape("a source's verified date is a date", "sources", "verified", dateForm, "source_id"),
		shape("a decision's date is a date", "decisions", "decided_on", dateForm, "decision_id"),
		shape("what a source says is at most 40 words", "rule_sources", "says", saysForm, "rule_id, n"),
		{
			Name:    "what a source says is at least 3 characters",
			Comment: "Less says nothing.",
			Query:   `SELECT rule_id, n FROM rule_sources WHERE length(says) < 3 ORDER BY rule_id, n;`,
		},
		{
			Name:    "a relation is one the rulebook knows",
			Comment: "relates, conflicts, depends or covers.",
			Query: `SELECT rule_id, related_rule_id FROM rule_relations ` +
				`WHERE relation NOT IN ('relates', 'conflicts', 'depends', 'covers') ORDER BY rule_id, related_rule_id;`,
		},
		{
			Name:    "a pair's target is one the rulebook knows",
			Comment: "One of the kinds of thing a tool is run on.",
			Query:   `SELECT rule_id, number FROM example_pairs WHERE target NOT IN (` + targets + `) ORDER BY rule_id, number;`,
		},
		{
			Name:    "a binding's target is one the rulebook knows",
			Comment: "One of the kinds of thing a tool is run on.",
			Query:   `SELECT rule_id, n FROM bindings WHERE target NOT IN (` + targets + `) ORDER BY rule_id, n;`,
		},
		shape("a rulebook's name is a slug", "rulebook", "name", slugForm, "name"),
		shape("a rulebook's version is three numbers", "rulebook", "version", semverForm, "name"),
		shape("the least engine version is three numbers", "rulebook", "min_engine", semverForm, "name"),
		shape("the address of the rulebook's pages is an https address", "rulebook", "docs_url", urlForm, "name"),
		shape("the address of the rulebook's explorer is an https address", "rulebook", "explorer_url", urlForm, "name"),
		shape("the version of a rulebook's base is three numbers", "rulebook_base", "version", semverForm, "other_rulebook"),
		shape("the name of a layer below a rulebook is a slug", "rulebook_bases", "other_rulebook", slugForm, "other_rulebook"),
		shape("the version of a layer below a rulebook is three numbers", "rulebook_bases", "version", semverForm, "other_rulebook"),
		shape("the fingerprint of a layer below a rulebook is a content hash", "rulebook_bases", "fingerprint", hashForm, "other_rulebook"),
		shape("the fingerprint of a rulebook's base is a content hash", "rulebook_base", "fingerprint", hashForm, "other_rulebook"),
	}
}
