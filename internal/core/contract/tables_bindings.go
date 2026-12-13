package contract

import "github.com/birdtable/go-sql/ddl"

// tools are the checking tools a binding names, by their slug.
func tools() ddl.Table {
	return ddl.Table{
		Name: "tools",
		Columns: []ddl.Column{
			required("tool_id"),                            // the tool's slug
			required("description"),                        // what the tool checks
			{Name: "hand_written_presets", Type: ddl.Bool}, // true: the tool's presets are written by hand, not rendered
		},
		PrimaryKey: []string{"tool_id"},
	}
}

// exampleTargets are the pairs of a rule, each one a good file and a bad one in
// a target type, which a proof run places at a binding's pair path.
func exampleTargets() ddl.Table {
	number := required("number")
	number.Type, number.Check = ddl.Integer, "number >= 1"
	return ddl.Table{
		Name: "example_pairs",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text}, // the rule the pair is of
			number,                            // the pair's folder number, from 1
			required("target"),                // the target type the pair is written in
		},
		PrimaryKey:  []string{"rule_id", "number"},
		ForeignKeys: []ddl.ForeignKey{refer("rules", "rule_id")},
	}
}

// bindings are the checks that hold a rule, one per tool entry. A binding's
// entry and its value are named entry and entry_value, since key and value are
// reserved words. The rule's line carries no position for a binding, so n is
// derived at load from its place in the list, as a source's is.
func bindings() ddl.Table {
	n := required("n")
	n.Type, n.Check = ddl.Integer, "n >= 1"
	severity := oneOf("severity", "error", "warning", "info", "off")
	reason := optional("reason")
	// A reason is given when the entry is off, and only then.
	reason.Check = "reason <> '' AND severity = 'off'"
	rung := required("rung")
	rung.Type, rung.Check = ddl.Integer, "rung >= 0 AND rung <= 6"
	pair := optional("pair")
	pair.Type, pair.Check = ddl.Integer, "pair >= 1"
	return ddl.Table{
		Name: "bindings",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text}, // the rule the binding holds
			n,                                 // the binding's position in the rule's list, from 1
			{Name: "tool_id", Type: ddl.Text}, // the tool that checks
			required("target"),                // the target type the tool is run on
			required("entry"),                 // the tool's entry; at rung 6 the review question
			{Name: "entry_value", Type: ddl.JSON, Nullable: true}, // the entry's value, any value, as JSON
			{Name: "options", Type: ddl.JSON, Nullable: true},     // the entry's options, a mapping, as JSON
			severity, // error, warning, info or off
			reason,   // why the entry is off
			rung,     // 0 an upstream preset to 6 a review
			oneOf("run_point", "edit", "commit", "push", "land", "review", "release", "deploy"), // when it runs
			optional("remedy"),    // the tool's fixer, named and never run
			pair,                  // the number of the pair that proves the binding
			optional("pair_path"), // the path the pair stands at in the fixture it runs in
			optional("tightens"),  // the rule of a parent or an import this binding tightens
			optional("checker"),   // the checker-code declaration the entry comes from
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
