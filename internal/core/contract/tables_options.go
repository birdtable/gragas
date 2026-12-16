package contract

import "github.com/birdtable/go-sql/ddl"

// bindingOptions are the options a binding declares for its tool's entry, one
// row for each option: what it is called, the type of its value, whether the
// entry must set it, the key the tool's own config calls it, and which way of
// the option's values is the stricter. A binding's `options` column holds the
// values; this table holds what they may be, so coreapi.ValidateRulebook, which loads
// the store with contract.TableChecks, refuses an option that is not declared,
// or one that is declared, required and left out, by two of those checks.
func bindingOptions() ddl.Table {
	n := required("n", "the binding's position in the rule's list, from 1")
	n.Type, n.Check = ddl.Integer, "n >= 1"
	needed := ddl.Column{Name: "is_required", Type: ddl.Bool, Comment: "whether the entry must set the option"}
	return ddl.Table{
		Name: "binding_options",
		Comment: "binding_options are the options a binding declares for its tool's entry, one row for each option: what it is called, the type of its value, whether the entry must set it, " +
			"the key the tool's own config calls it, and which way of the option's values is the stricter.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule the binding holds"},
			n,
			required("name", "the option's name in the rule's file"),
			oneOf("value_type", "the type of the option's value", "string", "number", "boolean", "list", "object"),
			needed,
			required("config_key", "the key the tool's own config calls it"),
			oneOf("stricter", "which way of its values is the stricter; none when they have no order", "higher", "lower", "on", "off", "none"),
		},
		PrimaryKey:  []string{"rule_id", "n", "name"},
		ForeignKeys: []ddl.ForeignKey{{Columns: []string{"rule_id", "n"}, Ref: "bindings", RefColumns: []string{"rule_id", "n"}}},
	}
}
