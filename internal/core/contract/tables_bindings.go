package contract

import "github.com/birdtable/go-sql/ddl"

// tools are the checking tools a binding names, by their slug.
func tools() ddl.Table {
	return ddl.Table{
		Name:    "tools",
		Comment: "tools are the checking tools a binding names, by their slug.",
		Columns: []ddl.Column{
			required("tool_id", "the tool's slug"),
			required("description", "what the tool checks"),
			{Name: "hand_written_presets", Type: ddl.Bool, Comment: "true: the tool's presets are written by hand, not rendered"},
			{Name: "parts", Type: ddl.List, Nullable: true, Comment: "the parts the tool is for, by slug; none: every project, so no file of it is left out"},
		},
		PrimaryKey: []string{"tool_id"},
	}
}

// exampleTargets are the pairs of a rule, each one a good file and a bad one in
// a target type, which a proof run places at a binding's pair path.
func exampleTargets() ddl.Table {
	number := required("number", "the pair's folder number, from 1")
	number.Type, number.Check = ddl.Integer, "number >= 1"
	return ddl.Table{
		Name:    "example_pairs",
		Comment: "example_pairs are the pairs of a rule, each one a good file and a bad one in a target type, which a proof run places at a binding's pair path.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule the pair is of"},
			number,
			required("target", "the target type the pair is written in"),
		},
		PrimaryKey:  []string{"rule_id", "number"},
		ForeignKeys: []ddl.ForeignKey{refer("rules", "rule_id")},
	}
}

// bindings are the checks that hold a rule, one per tool entry. A binding's
// entry and its value are named entry and entry_value, since key and value are
// reserved words. An entry that is off checks nothing, so it says no misses.
// The rule's line carries no position for a binding, so n is
// derived at load from its place in the list, as a source's is.
func misses() ddl.Column {
	c := optional("misses", "what of the rule the entry does not check, and empty where it holds the whole rule")
	c.Check = "misses IS NULL OR (misses <> '' AND severity <> 'off')"
	return c
}

// noTool is why no tool can judge a binding's rule, which the review alone may
// say.
func noTool() ddl.Column {
	c := optional("no_tool", "why no tool can judge the rule, on a review binding, and empty where a tool may come to check it")
	c.Check = "no_tool IS NULL OR no_tool <> ''"
	return c
}

func bindings() ddl.Table {
	n := required("n", "the binding's position in the rule's list, from 1")
	n.Type, n.Check = ddl.Integer, "n >= 1"
	severity := oneOf("severity", "error, warning, info or off", "error", "warning", "info", "off")
	reason := optional("reason", "why the entry is off")
	// A reason is given when the entry is off, and only then.
	reason.Check = "reason IS NULL OR (reason <> '' AND severity = 'off')"
	rung := required("rung", "0 an upstream preset to 6 a review")
	rung.Type, rung.Check = ddl.Integer, "rung >= 0 AND rung <= 6"
	pair := optional("pair", "the number of the pair that proves the binding")
	pair.Type, pair.Check = ddl.Integer, "pair >= 1"
	return ddl.Table{
		Name: "bindings",
		Comment: "bindings are the checks that hold a rule, one per tool entry. A binding's entry and its value are named entry and entry_value, since key and value are reserved words. " +
			"The rule's line carries no position for a binding, so n is derived at load from its place in the list, as a source's is.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule the binding holds"},
			n,
			{Name: "tool_id", Type: ddl.Text, Comment: "the tool that checks"},
			required("target", "the target type the tool is run on"),
			required("entry", "the tool's entry; at rung 6 the review question"),
			{Name: "entry_value", Type: ddl.JSON, Nullable: true, Comment: "the entry's value, any value, as JSON"},
			{Name: "options", Type: ddl.JSON, Nullable: true, Comment: "the entry's options, a mapping, as JSON"},
			severity,
			reason,
			misses(),
			noTool(),
			{Name: "fills", Type: ddl.JSON, Nullable: true, Comment: "the options a project's places fill, as JSON: the place's id by the option's path"},
			{Name: "shown_by", Type: ddl.JSON, Nullable: true, Comment: "what shows that a project has what a waiting binding is about, as JSON: a list of path patterns and dependency names"},
			rung,
			oneOf("run_point", "when it runs", "edit", "commit", "push", "land", "review", "release", "deploy"),
			optional("remedy", "the tool's fixer, named and never run"),
			pair,
			optional("pair_path", "the path the pair stands at in the fixture it runs in"),
			optional("tightens", "the rule of a parent or an import this binding tightens"),
			optional("checker", "the checker-code declaration the entry comes from"),
			{Name: "owner", Type: ddl.JSON, Nullable: true, Comment: "what, place and per of the one place the rule gives the ban's subject to, as JSON"},
		},
		PrimaryKey: []string{"rule_id", "n"},
		ForeignKeys: []ddl.ForeignKey{
			refer("rules", "rule_id"),
			refer("tools", "tool_id"),
			{Columns: []string{"rule_id", "pair"}, Ref: "example_pairs", RefColumns: []string{"rule_id", "number"}},
		},
		// One entry of one tool on one target is one binding of a rule.
		Indexes: []ddl.Index{{Name: "bindings_entry", Columns: []string{"rule_id", "tool_id", "target", "entry"}, Unique: true}},
	}
}
