package contract

import "github.com/birdtable/go-sql/ddl"

// The standing tables hold what the engine works out of a rulebook and the
// rulebook does not state: which of its bindings are proven and which are in
// an open conflict (core/link's StandingFacts), and the open conflicts
// themselves, and the releases that shipped each rule on trial
// (trial_tables.go). They are no part of Tables and no file of a rulebook folder,
// and empty the first two say nothing is proven and nothing blocked. The
// rule_standing view reads those two by these names.

// StandingTables is the standing tables, in no order.
func StandingTables() []ddl.Table {
	return []ddl.Table{
		bindingFacts("binding_proofs", "binding_proofs are the bindings the proof grid records a pass for."),
		bindingFacts("blocked_bindings", "blocked_bindings are the bindings in an open entry conflict."),
		conflictTable(),
		trialTable(),
	}
}

// StandingTableFiles is the file each standing table is written to and read
// from, by table name.
func StandingTableFiles() map[string]string {
	out := map[string]string{}
	for _, t := range StandingTables() {
		out[t.Name] = t.Name + ".jsonl"
	}
	return out
}

// bindingFacts is a table whose rows each name one binding, by its place.
func bindingFacts(name, comment string) ddl.Table {
	return ddl.Table{
		Name:    name,
		Comment: comment,
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "the rule the binding holds"},
			{Name: "n", Type: ddl.Integer, Comment: "the binding's position in the rule's list, from 1"},
		},
		PrimaryKey:  []string{"rule_id", "n"},
		ForeignKeys: []ddl.ForeignKey{{Columns: []string{"rule_id", "n"}, Ref: "bindings", RefColumns: []string{"rule_id", "n"}}},
	}
}
