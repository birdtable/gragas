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
	n := required("n")
	n.Type, n.Check = ddl.Integer, "n >= 1"
	needed := ddl.Column{Name: "is_required", Type: ddl.Bool}
	return ddl.Table{
		Name: "binding_options",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text}, // the rule the binding holds
			n,                                 // the binding's position in the rule's list, from 1
			required("name"),                  // the option's name in the rule's file
			oneOf("value_type", "string", "number", "boolean", "list", "object"), // the type of the option's value
			needed,                 // whether the entry must set the option
			required("config_key"), // the key the tool's own config calls it
			oneOf("stricter", "higher", "lower", "on", "off", "none"), // which way of its values is the stricter; none when they have no order
		},
		PrimaryKey:  []string{"rule_id", "n", "name"},
		ForeignKeys: []ddl.ForeignKey{{Columns: []string{"rule_id", "n"}, Ref: "bindings", RefColumns: []string{"rule_id", "n"}}},
	}
}
