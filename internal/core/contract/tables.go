package contract

import (
	"strings"

	"github.com/birdtable/go-sql/ddl"
)

// The published tables, as go-sql ddl.Table values: the one place a table, a
// column, a key or a CHECK of the rulebook's store is written. The store
// adapter is handed Tables at start and renders them; nothing here builds SQL
// from data, and no table or column is named for a dimension.
//
// A comment per table and per column is written once, as the Go comment on
// its value. go-sql v0.3.0's ddl has a Comment field on a table and on a
// column, rendered as COMMENT ON; each moves into the field, and the naming
// test reads it there, in the change that regenerates the rendered goldens.
//
// A foreign key names the rows it points at. DuckDB is given none by ddl.Render,
// so ddl.References is what a load runs to find a link to nothing.

// Table is one published table, as a port that loads them takes it.
type Table = ddl.Table

// Tables is every published table, in no order: Render sorts them by name.
func Tables() []ddl.Table {
	return []ddl.Table{
		dimensions(), tags(), tagRelations(), tagTerms(), tagMatchers(), scopes(), scopeTags(),
		rules(), ruleReasoning(), rulebook(), ruleTags(), ruleScopes(),
		exemptions(), exemptionSources(), ruleSources(), ruleRelations(), ruleAliases(),
		sources(), decisions(), terms(), documents(), documentSections(),
		locks(), lockFiles(), lockTools(), lockPlugins(),
		tools(), exampleTargets(), bindings(),
		documentTags(), documentScopes(),
		rulebookOwners(), rulebookAllows(), rulebookBase(), rulebookBases(), rulebookBaseAllows(), testedTools(), testedPlugins(), testedAdapters(),
		projectHolds(),
		savedQueries(),
		places(), rowRulebooks(),
	}
}

// places are what a project says about itself for the bindings to use. A
// binding's fills names one.
func places() ddl.Table {
	return ddl.Table{
		Name:    "places",
		Comment: "places are what a project fills in about itself, for the options of a binding.",
		Columns: []ddl.Column{
			required("place_id", "the place's own name, assigned in the rulebook"),
			oneOf("shape", "what the project gives: a list of paths, named groups of paths, or words", "paths", "sets", "words"),
			required("line", "what the project is asked for, in one line"),
			{Name: "example", Type: ddl.JSON, Nullable: true, Comment: "values in the place's own shape that a prove run fills it with; never offered to a project"},
			{Name: "exempts", Type: ddl.Bool, Nullable: true, Comment: "true where the rule does not hold in the place; missing otherwise"},
			{Name: "one", Type: ddl.Bool, Nullable: true, Comment: "true where the project names exactly one thing; missing otherwise"},
			{Name: "own_groups", Type: ddl.Bool, Nullable: true, Comment: "true where a project names groups of a set that the example has not; missing otherwise"},
		},
		PrimaryKey: []string{"place_id"},
	}
}

// required is a text column that is never null or empty.
func required(column, comment string) ddl.Column {
	return ddl.Column{Name: column, Type: ddl.Text, Check: column + " <> ''", Comment: comment}
}

// optionalOf is oneOf in a column that may be null.
func optionalOf(column, comment string, values ...string) ddl.Column {
	c := oneOf(column, comment, values...)
	c.Nullable = true
	return c
}

// optional is a text column that is null or not empty.
func optional(column, comment string) ddl.Column {
	return ddl.Column{Name: column, Type: ddl.Text, Nullable: true, Check: column + " <> ''", Comment: comment}
}

// oneOf is a required text column that holds one of values.
func oneOf(column, comment string, values ...string) ddl.Column {
	return ddl.Column{Name: column, Type: ddl.Text, Check: column + " IN ('" + strings.Join(values, "', '") + "')", Comment: comment}
}

// refer is a foreign key from columns to the same-named columns of ref.
func refer(ref string, columns ...string) ddl.ForeignKey {
	return ddl.ForeignKey{Columns: columns, Ref: ref, RefColumns: columns}
}

// dimensions are the ways a tag can say what a package or a file is. A name is
// a row value, never a table or a column.
func dimensions() ddl.Table {
	zero := "'nothing'"
	return ddl.Table{
		Name:    "dimensions",
		Comment: "dimensions are the ways a tag can say what a package or a file is. A name is a row value, never a table or a column.",
		Columns: []ddl.Column{
			required("dimension_id", "the dimension's own name, read from the rulebook"),
			required("description", "what the dimension tells about a package"),
			{Name: "when_missing", Type: ddl.Text, Default: &zero,
				Check: "when_missing IN ('refuse', 'warn', 'nothing')", Comment: "what happens when a package has no tag of it"},
		},
		PrimaryKey: []string{"dimension_id"},
	}
}

// tags are the values of a dimension a package or a file can hold.
func tags() ddl.Table {
	return ddl.Table{
		Name:    "tags",
		Comment: "tags are the values of a dimension a package or a file can hold.",
		Columns: []ddl.Column{
			required("tag_id", "the tag's own name"),
			required("dimension_id", "the dimension the tag is a value of"),
			required("description", "what holding the tag says"),
			position("where the tag stands among its siblings, from 1; none comes last"),
			optional("name", "what the tag is called, when not by its description"),
			optional("line", "what the rules filed under the tag are about, in one line"),
		},
		PrimaryKey:  []string{"tag_id"},
		ForeignKeys: []ddl.ForeignKey{refer("dimensions", "dimension_id")},
	}
}

// position is where a row stands among its siblings, the rows of its list that
// share its place. A row without one comes after those with one.
func position(comment string) ddl.Column {
	return ddl.Column{Name: "position", Type: ddl.Integer, Nullable: true, Check: "position >= 1", Comment: comment}
}

// tagRelations say what a tag implies: a tag that implies another holds it too.
func tagRelations() ddl.Table {
	return ddl.Table{
		Name:    "tag_relations",
		Comment: "tag_relations say what a tag implies: a tag that implies another holds it too.",
		Columns: []ddl.Column{
			{Name: "tag_id", Type: ddl.Text, Comment: "the tag that implies"},
			{Name: "related_tag_id", Type: ddl.Text, Comment: "the tag it implies"},
			oneOf("relation", "the one relation there is", "implies"),
		},
		PrimaryKey: []string{"tag_id", "related_tag_id", "relation"},
		ForeignKeys: []ddl.ForeignKey{
			{Columns: []string{"tag_id"}, Ref: "tags", RefColumns: []string{"tag_id"}},
			{Columns: []string{"related_tag_id"}, Ref: "tags", RefColumns: []string{"tag_id"}},
		},
	}
}

// tagTerms are the words a search for a tag also matches: free text, one row a
// word. No file of a rulebook's folder fills the table.
func tagTerms() ddl.Table {
	return ddl.Table{
		Name:    "tag_terms",
		Comment: "tag_terms are the words a search for a tag also matches: free text, one row a word. No file of a rulebook's folder fills it.",
		Columns: []ddl.Column{
			{Name: "tag_id", Type: ddl.Text, Comment: "the tag the word finds"},
			required("term", "the word"),
		},
		PrimaryKey:  []string{"tag_id", "term"},
		ForeignKeys: []ddl.ForeignKey{refer("tags", "tag_id")},
	}
}

// tagMatchers say how a tag is given to a file or a package.
func tagMatchers() ddl.Table {
	// The CHECK that reads more than one column is written on matcher_kind: a
	// dependency or a declared tag is named, any other is a glob pattern, which
	// the core matches as a doublestar glob, so no expression is kept.
	kind := oneOf("matcher_kind", "how: a path, a file present, a dependency or a declaration", "path", "file_present", "dependency", "declared")
	kind.Check += " AND ((matcher_kind IN ('dependency', 'declared') AND name IS NOT NULL AND name <> '')" +
		" OR (matcher_kind NOT IN ('dependency', 'declared') AND pattern IS NOT NULL AND pattern <> ''))"
	return ddl.Table{
		Name:    "tag_matchers",
		Comment: "tag_matchers say how a tag is given to a file or a package.",
		Columns: []ddl.Column{
			{Name: "matcher_id", Type: ddl.Integer, Identity: true, Comment: "the database numbers a matcher"},
			{Name: "tag_id", Type: ddl.Text, Comment: "the tag the matcher gives"},
			kind,
			{Name: "pattern", Type: ddl.Text, Nullable: true, Comment: "the glob, for a path or a file"},
			{Name: "name", Type: ddl.Text, Nullable: true, Comment: "the dependency or the declared name"},
		},
		PrimaryKey:  []string{"matcher_id"},
		ForeignKeys: []ddl.ForeignKey{refer("tags", "tag_id")},
	}
}

// scopes are the places a rule applies: a set of tags a package or a file must
// hold, or must not.
func scopes() ddl.Table {
	return ddl.Table{
		Name:    "scopes",
		Comment: "scopes are the places a rule applies: a set of tags a package or a file must hold, or must not.",
		Columns: []ddl.Column{
			required("scope_id", "the scope's own name, assigned in the rulebook"),
			required("description", "where it applies"),
		},
		PrimaryKey: []string{"scope_id"},
	}
}

// scopeTags are the tags a scope requires or excludes.
func scopeTags() ddl.Table {
	return ddl.Table{
		Name:    "scope_tags",
		Comment: "scope_tags are the tags a scope requires or excludes.",
		Columns: []ddl.Column{
			{Name: "scope_id", Type: ddl.Text, Comment: "the scope"},
			{Name: "tag_id", Type: ddl.Text, Comment: "the tag"},
			{Name: "is_excluded", Type: ddl.Bool, Comment: "true: the scope holds only where the tag is absent"},
		},
		PrimaryKey:  []string{"scope_id", "tag_id"},
		ForeignKeys: []ddl.ForeignKey{refer("scopes", "scope_id"), refer("tags", "tag_id")},
	}
}

// rules are the rules themselves, the short fields. The reasoning, the links
// and the sources are tables of their own.
func rules() ddl.Table {
	return ddl.Table{
		Name:    "rules",
		Comment: "rules are the rules themselves, the short fields. The reasoning, the links and the sources are tables of their own.",
		Columns: []ddl.Column{
			required("rule_id", "the rule's own name"),
			required("statement", "what the rule says"),
			oneOf("strength", "how binding the rule is", "must", "should", "may"),
			oneOf("status", "where it is in its life", "active", "proposed", "trial", "retired"),
			oneOf("origin", "written for this rulebook, carried from an older one, or borrowed from an import", "authored", "imported", "migrated"),
			optional("replaced_by_rule_id", "the rule that replaces this one, when it is retired"),
			optional("review_by", "the day the rule is to be reviewed by, YYYY-MM-DD; a release's health numbers count a date past"),
			optional("zero_by", "the day by which a binding is to hold the rule, YYYY-MM-DD; a must or should rule still planned after it is a finding"),
			{Name: "files", Type: ddl.List, Nullable: true, Comment: "the path patterns of the files the rule is about, or \"repository\" alone for the repository as a whole; none: not said"},
			{Name: "from_rulebook", Type: ddl.Text, Nullable: true, Check: "from_rulebook <> ''", Comment: "the rulebook of a base the rule was written in, null for the rulebook's own"},
			optionalOf("level", "the level a rulebook on a base gives the rule where no project's line says another; null: not said", "error", "warn", "report"),
		},
		PrimaryKey:  []string{"rule_id"},
		ForeignKeys: []ddl.ForeignKey{{Columns: []string{"replaced_by_rule_id"}, Ref: "rules", RefColumns: []string{"rule_id"}}},
	}
}

// ruleReasoning is why a rule is as it is: one row a rule.
func ruleReasoning() ddl.Table {
	return ddl.Table{
		Name:    "rule_reasoning",
		Comment: "rule_reasoning is why a rule is as it is: one row a rule.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule"},
			optional("definition", "what the rule means"),
			{Name: "pros", Type: ddl.List, Comment: "what is for it, [] when none"},
			{Name: "cons", Type: ddl.List, Comment: "what is against it, [] when none"},
			optional("decision", "the decision that settled it, when one did"),
		},
		PrimaryKey:  []string{"rule_id"},
		ForeignKeys: []ddl.ForeignKey{refer("rules", "rule_id")},
	}
}

// ruleTags are the tags a rule is filed under.
func ruleTags() ddl.Table {
	return link("rule_tags", "the tags a rule is filed under", "rule_id", "rules", "tag_id", "tags")
}

// ruleScopes are the scopes a rule applies in.
func ruleScopes() ddl.Table {
	return link("rule_scopes", "the scopes a rule applies in", "rule_id", "rules", "scope_id", "scopes")
}

// link is a table of two keys that say a thing of the first belongs with a
// thing of the second.
func link(table, comment, first, firstTable, second, secondTable string) ddl.Table {
	return ddl.Table{
		Name:    table,
		Comment: comment,
		Columns: []ddl.Column{
			{Name: first, Type: ddl.Text, Comment: "the thing that has the other"},
			{Name: second, Type: ddl.Text, Comment: "the thing it has"},
		},
		PrimaryKey:  []string{first, second},
		ForeignKeys: []ddl.ForeignKey{refer(firstTable, first), refer(secondTable, second)},
	}
}

// exemptions say a scope is exempt from a rule, and why.
func exemptions() ddl.Table {
	return ddl.Table{
		Name:    "exemptions",
		Comment: "exemptions say a scope is exempt from a rule, and why.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule"},
			{Name: "scope_id", Type: ddl.Text, Comment: "the scope it does not apply in"},
			required("reason", "why"),
		},
		PrimaryKey:  []string{"rule_id", "scope_id"},
		ForeignKeys: []ddl.ForeignKey{refer("rules", "rule_id"), refer("scopes", "scope_id")},
	}
}

// sourceColumns are the columns of a reference to a source, as a rule and an
// exemption both carry it, after the keys that tell whose it is. n is the
// reference's position in the line's sources list: the load derives it, the
// line does not carry it, so the round trip keeps the order. A rule's source
// backs its statement or its check; an exemption's backs its reason, so it has
// no backs.
func sourceColumns(backs bool) []ddl.Column {
	n := required("n", "the position in the line's sources list, from 1")
	n.Type, n.Check = ddl.Integer, "n >= 1"
	cols := []ddl.Column{
		n,
		required("source_id", "the source that backs it"),
	}
	if backs {
		cols = append(cols, oneOf("backs", "what it backs: the statement, or the check", "statement", "check"))
	}
	return append(cols,
		optional("location", "where in the source, when it says"),
		optional("says", "what the source says there, when quoted"),
	)
}

// exemptionSources are what backs an exemption's reason, in the shape of rule_sources without backs.
func exemptionSources() ddl.Table {
	return ddl.Table{
		Name:    "exemption_sources",
		Comment: "exemption_sources are what backs an exemption's reason, in the shape of rule_sources without backs.",
		Columns: append([]ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the exempted rule"},
			{Name: "scope_id", Type: ddl.Text, Comment: "the scope"},
		}, sourceColumns(false)...),
		PrimaryKey:  []string{"rule_id", "scope_id", "n"},
		ForeignKeys: []ddl.ForeignKey{refer("exemptions", "rule_id", "scope_id"), refer("sources", "source_id")},
		// One source may be cited at two places, so the place is part of the key.
		// NULLs repeat in a UNIQUE: the check query of exemptionSources refuses the copy with none.
		Indexes: []ddl.Index{{Name: "exemption_sources_reference", Columns: []string{"rule_id", "scope_id", "source_id", "location"}, Unique: true}},
	}
}

// ruleSources are what backs a rule: its statement or its check.
func ruleSources() ddl.Table {
	return ddl.Table{
		Name:    "rule_sources",
		Comment: "rule_sources are what backs a rule: its statement or its check.",
		Columns: append([]ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule"},
		}, sourceColumns(true)...),
		PrimaryKey:  []string{"rule_id", "n"},
		ForeignKeys: []ddl.ForeignKey{refer("rules", "rule_id"), refer("sources", "source_id")},
		// One source may be cited at two places of one rule, so the place is part of the key.
		// NULLs repeat in a UNIQUE: the check query of ruleSources refuses the copy with none.
		Indexes: []ddl.Index{{Name: "rule_sources_reference", Columns: []string{"rule_id", "source_id", "backs", "location"}, Unique: true}},
	}
}

// ruleAliases are the ids a rule had before it was renumbered. A table of its
// own, so that they stay where a history is restarted.
func ruleAliases() ddl.Table {
	return ddl.Table{
		Name:    "rule_aliases",
		Comment: "rule_aliases are the ids a rule had before it was renumbered.",
		Columns: []ddl.Column{
			{Name: "alias", Type: ddl.Text, Comment: "an id the rule had before"},
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule"},
		},
		PrimaryKey:  []string{"alias"},
		ForeignKeys: []ddl.ForeignKey{refer("rules", "rule_id")},
	}
}

// ruleRelations say how a rule relates to another.
func ruleRelations() ddl.Table {
	return ddl.Table{
		Name:    "rule_relations",
		Comment: "rule_relations say how a rule relates to another.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule"},
			{Name: "related_rule_id", Type: ddl.Text, Comment: "the rule it relates to"},
			required("relation", "how"),
		},
		PrimaryKey: []string{"rule_id", "related_rule_id", "relation"},
		ForeignKeys: []ddl.ForeignKey{
			{Columns: []string{"rule_id"}, Ref: "rules", RefColumns: []string{"rule_id"}},
			{Columns: []string{"related_rule_id"}, Ref: "rules", RefColumns: []string{"rule_id"}},
		},
	}
}
