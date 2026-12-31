package contract

import "github.com/birdtable/go-sql/ddl"

// LineTables are the tables every load of a rulebook declares beside Tables:
// those a file is only read in by, and checkers.
func LineTables() []ddl.Table {
	return append(readInTables(), Checkers())
}

// readInTables hold files as they are written. A load fills the published
// tables from them, and nothing queries them.
func readInTables() []ddl.Table {
	return []ddl.Table{RuleLines(), RulebookFile(), GuideFiles()}
}

// DropReadIn is the statements that take those tables out of a loaded store,
// once the fills and the checks are through.
func DropReadIn() []string {
	var out []string
	for _, t := range readInTables() {
		out = append(out, "DROP TABLE "+t.Name)
	}
	return out
}

// RuleLines is the table a rule file is read into, one row a line:
// <layer>/<part>/rules/<concern>.jsonl of a rulebook and of its release. It is
// not published: FillRuleLines writes the published tables from it, so a reader
// of the published rules table and its neighbours reads one form, whatever holds the file. A
// key left out of a line is null.
func RuleLines() ddl.Table {
	text := func(name string) ddl.Column { return ddl.Column{Name: name, Type: ddl.Text, Nullable: true} }
	nested := func(name string) ddl.Column { return ddl.Column{Name: name, Type: ddl.JSON, Nullable: true} }
	return ddl.Table{
		Name:    "rule_lines",
		Comment: "a rule's line as its file holds it",
		Columns: []ddl.Column{
			{Name: "id", Type: ddl.Text, Comment: "the rule's own name"},
			text("statement"), text("strength"), text("status"), text("replaced_by"), text("origin"),
			text("review_by"), text("zero_by"), text("from"), text("level"),
			nested("files"), nested("scopes"), nested("tags"), nested("reasoning"), nested("sources"),
			nested("relations"), nested("exemptions"), nested("pairs"), nested("bindings"), nested("replaces"), nested("aliases"),
		},
		PrimaryKey: []string{"id"},
	}
}

// FillRuleLines is the statements that write the rule tables from rule_lines,
// in an order their rows may be read in. They use nothing but DuckDB, and no
// more of it than the explorer's build of DuckDB has, so that a browser runs
// the same statements over the same files.
func FillRuleLines() []string {
	const (
		// listed is one row an element of the list in column, with its place
		// from 1.
		listed = "(SELECT id AS rule_id, unnest(l) AS v, generate_subscripts(l, 1) AS n FROM " +
			"(SELECT id, from_json("
		ofRules = ", '[\"json\"]') AS l FROM rule_lines))"
	)
	list := func(column string) string { return listed + column + ofRules }
	return []string{
		`INSERT INTO rules (rule_id, statement, strength, status, origin, replaced_by_rule_id, review_by, zero_by, files, from_rulebook, level)
SELECT id, statement,
  CASE WHEN bindings IS NULL THEN coalesce(strength, 'should') ELSE strength END,
  CASE WHEN bindings IS NULL THEN coalesce(status, 'proposed') ELSE status END,
  CASE WHEN bindings IS NULL THEN coalesce(origin, 'authored') ELSE origin END,
  replaced_by, review_by, zero_by, from_json(files, '["VARCHAR"]'), "from", level FROM rule_lines`,
		`INSERT INTO rule_aliases (rule_id, alias) SELECT rule_id, v->>'$' FROM ` + list("aliases"),
		`INSERT INTO rule_scopes (rule_id, scope_id) SELECT rule_id, v->>'$' FROM ` + list("scopes"),
		`INSERT INTO rule_tags (rule_id, tag_id) SELECT rule_id, v->>'$' FROM ` + list("tags"),
		`INSERT INTO rule_reasoning (rule_id, definition, pros, cons, decision)
SELECT id, reasoning->>'$.definition', coalesce(from_json(reasoning->'$.pros', '["VARCHAR"]'), []), coalesce(from_json(reasoning->'$.cons', '["VARCHAR"]'), []), reasoning->>'$.decision'
FROM rule_lines WHERE reasoning IS NOT NULL`,
		`INSERT INTO rule_sources (rule_id, n, source_id, location, says, backs)
SELECT rule_id, n, v->>'$.ref', v->>'$.where', v->>'$.says', v->>'$.backs' FROM ` + list("sources"),
		`INSERT INTO rule_relations (rule_id, relation, related_rule_id)
SELECT id, relation, unnest(from_json(json_extract(relations, '$."' || relation || '"'), '["VARCHAR"]'))
FROM (SELECT id, relations, unnest(json_keys(relations)) AS relation FROM rule_lines WHERE relations IS NOT NULL)`,
		`INSERT INTO exemptions (rule_id, scope_id, reason) SELECT rule_id, v->>'$.scope', v->>'$.reason' FROM ` + list("exemptions"),
		`INSERT INTO example_pairs (rule_id, number, target)
SELECT rule_id, CAST(v->>'$.number' AS BIGINT), v->>'$.target' FROM ` + list("pairs"),
		`INSERT INTO bindings (rule_id, n, tool_id, target, entry, entry_value, options, severity, reason, misses, no_tool, fills, shown_by, rung, run_point, remedy, pair, pair_path, tightens, checker, owner)
SELECT rule_id, n, v->>'$.tool', v->>'$.target', v->>'$.entry', v->'$.value', v->'$.options',
  v->>'$.severity', v->>'$.reason', v->>'$.misses', v->>'$.no_tool', v->'$.fills', v->'$.shown_by', CAST(v->>'$.rung' AS BIGINT), v->>'$.run_point', v->>'$.remedy',
  CAST(v->>'$.pair' AS BIGINT), v->>'$.pair_path', v->>'$.tightens', v->>'$.checker', v->'$.owner'
FROM ` + list("bindings"),
	}
}
